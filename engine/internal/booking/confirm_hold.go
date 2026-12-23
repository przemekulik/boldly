// ConfirmHold: turns a customer's hold into a booking, all or nothing (ADR 0017).

package booking

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/inventory"
	"github.com/przemekulik/boldly/engine/internal/outbox"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// ConfirmHold books the cabins of the hold for the customer in the call's headers.
func (s *Service) ConfirmHold(
	ctx context.Context,
	req *connect.Request[bookingv1.ConfirmHoldRequest],
) (*connect.Response[bookingv1.ConfirmHoldResponse], error) {
	// Who is asking, from the headers the adapter set (internal/caller).
	c, err := caller.FromHeader(req.Header())
	if err != nil {
		return nil, s.errs.RejectCaller(ctx, "no valid caller", err)
	}
	// The request's form; its error message is a fixed reason, so it serves as the log's reason too.
	in, err := readConfirmHold(req.Msg)
	if err != nil {
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	booking, err := s.confirmHold(ctx, c, in)
	if err != nil {
		return nil, err // already an answer for the client (a connect error)
	}
	return connect.NewResponse(&bookingv1.ConfirmHoldResponse{Booking: booking}), nil
}

// confirmHold does all the database work of ConfirmHold in one transaction: either everything it writes is saved
// (inventory's changes, the booking with its cabins, treks and travellers, the audit record and the event) or nothing
// is. Every error it returns is ready for the client.
func (s *Service) confirmHold(ctx context.Context, c caller.Caller, in confirmInput) (*bookingv1.Booking, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("begin: %w", err))
	}
	// Undoes everything on any early return below, inventory's changes included; does nothing after the commit.
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx) // the queries, inside this transaction

	// Inventory's part first: it locks the hold, so of two requests for the same hold one waits here until the other
	// is done.
	hold, err := inventory.ConfirmHold(ctx, q, c.CustomerID, in.holdID)
	switch {
	case errors.Is(err, inventory.ErrHoldConfirmed):
		return s.replay(ctx, tx, c, in) // perhaps by an earlier try of this same request
	case errors.Is(err, inventory.ErrHoldNotFound):
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("hold %q not found", in.holdID))
	case errors.Is(err, inventory.ErrHoldExpired), errors.Is(err, inventory.ErrVoyageClosed):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, s.errs.Hide(ctx, err)
	}

	row, err := insertBooking(ctx, q, db.InsertBookingParams{
		CustomerID: c.CustomerID, VoyageID: hold.VoyageID, HoldID: in.holdID, IdempotencyKey: in.key,
		Currency: hold.Currency,
	}, newReference)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok &&
		pgErr.ConstraintName == "booking_customer_id_idempotency_key_key" {
		// One key per booking: this customer used it to confirm another hold.
		return nil, errKeyReused()
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	for _, cb := range hold.Cabins {
		err := q.InsertBookingCabin(ctx, db.InsertBookingCabinParams{
			BookingID: row.ID, CabinClassID: cb.CabinClassID, Cabins: cb.Cabins, Price: cb.Price,
		})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("insert booking cabin: %w", err))
		}
	}

	// Now that the booking's cabins are known: does everyone fit?
	room, err := q.CountBookingGuestRoom(ctx, row.ID)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("count guest room: %w", err))
	}
	if int64(len(in.travellers)) > room {
		err := errors.New("more travellers than the cabins have room for")
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}
	for _, t := range hold.Treks {
		// Only now is it known how many people really come; the hold's limit was the cabins' room (ADR 0019 rule 5).
		if int(t.Places) > len(in.travellers) {
			err := errors.New("fewer travellers than places on a trek")
			return nil, s.errs.Reject(ctx, err.Error(), err)
		}
		err := q.InsertBookingTrek(ctx, db.InsertBookingTrekParams{
			BookingID: row.ID, TrekID: t.TrekID, Places: t.Places, Price: t.Price,
		})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("insert booking trek: %w", err))
		}
	}
	for i, t := range in.travellers {
		err := q.InsertTraveller(ctx, db.InsertTravellerParams{
			BookingID: row.ID, Seq: int32(i + 1), GivenName: t.givenName, FamilyName: t.familyName,
		})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("insert traveller: %w", err))
		}
	}

	// The record of who did it (ADR 0007) and the event for subscribers (ADR 0013), in the same transaction.
	subject := "booking:" + row.Reference
	if err := audit.Write(ctx, q, c, "booking.confirm", subject); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	event := newBookingConfirmed(row.Reference, c.CustomerID, in.holdID, hold)
	if err := outbox.Add(ctx, q, "booking.confirmed", subject, event); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("commit: %w", err))
	}
	return toBooking(row, contents{
		currency: hold.Currency, cabins: hold.Cabins, treks: hold.Treks, travellers: in.travellers,
	}), nil
}

// replay answers a request for a hold that is already confirmed. If an earlier try of the same request did it, the
// client gets that booking again, as it is now. It changes nothing and adds no event, but the answer shows personal
// data, so it is recorded as a read. tx is still clean: inventory.ConfirmHold refuses a confirmed hold before it
// changes anything.
func (s *Service) replay(
	ctx context.Context, tx pgx.Tx, c caller.Caller, in confirmInput,
) (*bookingv1.Booking, error) {
	q := db.New(tx)
	first, err := q.GetBookingByHold(ctx, in.holdID)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get booking by hold: %w", err))
	}
	if first.IdempotencyKey != in.key {
		return nil, connect.NewError(connect.CodeFailedPrecondition, inventory.ErrHoldConfirmed)
	}

	covers, err := readContents(ctx, q, first.ID, first.Currency)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	if !slices.Equal(covers.travellers, in.travellers) {
		return nil, errKeyReused()
	}

	return s.showBooking(ctx, tx, c, first, covers)
}

// errKeyReused is the answer to a key that belongs to an earlier, different request (ADR 0012 rule 3).
func errKeyReused() error {
	return connect.NewError(connect.CodeAlreadyExists,
		errors.New("idempotency_key was already used for a different request"))
}
