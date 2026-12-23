// CancelBooking: ends a customer's booking and puts its cabins back on sale, all or nothing (ADR 0018).

package booking

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/inventory"
	"github.com/przemekulik/boldly/engine/internal/outbox"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// CancelBooking cancels the booking with this reference for the customer in the call's headers.
func (s *Service) CancelBooking(
	ctx context.Context,
	req *connect.Request[bookingv1.CancelBookingRequest],
) (*connect.Response[bookingv1.CancelBookingResponse], error) {
	c, err := caller.FromHeader(req.Header())
	if err != nil {
		return nil, s.errs.RejectCaller(ctx, "no valid caller", err)
	}
	reference := req.Msg.GetReference()
	if err := checkReference(reference); err != nil {
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	booking, err := s.cancelBooking(ctx, c, reference)
	if err != nil {
		return nil, err // already an answer for the client (a connect error)
	}
	return connect.NewResponse(&bookingv1.CancelBookingResponse{Booking: booking}), nil
}

// cancelBooking does all the database work of CancelBooking in one transaction: the booking, inventory's counters, the
// audit record and the event change together or not at all. Every error it returns is ready for the client.
func (s *Service) cancelBooking(ctx context.Context, c caller.Caller, reference string) (*bookingv1.Booking, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("begin: %w", err))
	}
	// Undoes everything on any early return below; does nothing after the commit.
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx) // the queries, inside this transaction

	// The lock comes first: of two requests for the same booking, one waits here until the other is done.
	row, err := q.LockBooking(ctx, db.LockBookingParams{Reference: reference, CustomerID: c.CustomerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("booking %q not found", reference))
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("lock booking: %w", err))
	}
	covers, err := readContents(ctx, q, row.ID, row.Currency)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	// Before asking inventory, which refuses after departure: the second answer is the same as the first even then.
	// Nothing changes, but the answer shows personal data, so it is recorded as a read.
	if row.Status == "cancelled" {
		return s.showBooking(ctx, tx, c, row, covers)
	}

	err = inventory.ReturnBooked(ctx, q, row.VoyageID, covers.cabins, covers.treks)
	if errors.Is(err, inventory.ErrVoyageDeparted) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	row, err = q.MarkBookingCancelled(ctx, row.ID)
	if err != nil { // "no rows" too: it can't happen while the lock works, and must not return anything twice
		return nil, s.errs.Hide(ctx, fmt.Errorf("mark booking cancelled: %w", err))
	}

	// The record of who did it (ADR 0007) and the event for subscribers (ADR 0013), in the same transaction.
	subject := "booking:" + row.Reference
	if err := audit.Write(ctx, q, c, "booking.cancel", subject); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	event := bookingCancelled{
		Reference: row.Reference, CustomerID: c.CustomerID, VoyageID: row.VoyageID,
		Cabins: toEventCabins(covers.cabins), Treks: toEventTreks(covers.treks),
	}
	if err := outbox.Add(ctx, q, "booking.cancelled", subject, event); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("commit: %w", err))
	}
	return toBooking(row, covers), nil
}
