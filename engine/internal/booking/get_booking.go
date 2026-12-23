// GetBooking: shows a customer their booking, and records that it was read (ADR 0007).

package booking

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// GetBooking gives the booking with this reference to the customer in the call's headers.
func (s *Service) GetBooking(
	ctx context.Context,
	req *connect.Request[bookingv1.GetBookingRequest],
) (*connect.Response[bookingv1.GetBookingResponse], error) {
	c, err := caller.FromHeader(req.Header())
	if err != nil {
		return nil, s.errs.RejectCaller(ctx, "no valid caller", err)
	}
	reference := req.Msg.GetReference()
	if err := checkReference(reference); err != nil {
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	booking, err := s.getBooking(ctx, c, reference)
	if err != nil {
		return nil, err // already an answer for the client (a connect error)
	}
	return connect.NewResponse(&bookingv1.GetBookingResponse{Booking: booking}), nil
}

// getBooking reads the booking and writes the audit record in one transaction. It returns the booking only after the
// commit: a booking whose record can't be saved is not shown. Every error it returns is ready for the client.
func (s *Service) getBooking(ctx context.Context, c caller.Caller, reference string) (*bookingv1.Booking, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("begin: %w", err))
	}
	defer func() { _ = tx.Rollback(ctx) }() // does nothing after the commit
	q := db.New(tx)                         // the queries, inside this transaction

	row, err := q.GetBooking(ctx, db.GetBookingParams{Reference: reference, CustomerID: c.CustomerID})
	if errors.Is(err, pgx.ErrNoRows) {
		// No audit record: nothing personal was shown.
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("booking %q not found", reference))
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get booking: %w", err))
	}
	covers, err := readContents(ctx, q, row.ID, row.Currency)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	return s.showBooking(ctx, tx, c, row, covers)
}

// showBooking records that the customer read the booking, ends the transaction, and returns the booking. Everything
// that shows a booking without changing it goes through here: GetBooking, and requests repeated after the change was
// made. Every error it returns is ready for the client.
func (s *Service) showBooking(
	ctx context.Context, tx pgx.Tx, c caller.Caller, row db.Booking, covers contents,
) (*bookingv1.Booking, error) {
	if err := audit.Write(ctx, db.New(tx), c, "booking.read", "booking:"+row.Reference); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("commit: %w", err))
	}
	return toBooking(row, covers), nil
}
