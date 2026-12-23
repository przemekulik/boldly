// ConfirmHold: inventory's part of turning a hold into a booking (ADR 0017 rules 1 and 2).

package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// The reasons ConfirmHold refuses a hold. They are fixed values, so the caller can tell them apart with errors.Is and
// give the customer the right answer; any other error is a fault on our side.
var (
	ErrHoldNotFound  = errors.New("hold not found") // also for another customer's hold: not even that it exists is told
	ErrHoldExpired   = errors.New("hold has expired")
	ErrHoldConfirmed = errors.New("hold is already confirmed")
	ErrVoyageClosed  = errors.New("voyage can no longer be booked") // cancelled, completed or departed
	// Temporary: refused until a booking can keep the treks (ADR 0019), because confirming now would lose them.
	ErrHoldHasTreks = errors.New("holds with treks can't be confirmed yet")
)

// ConfirmedHold is what a confirmed hold covered: the booking module writes its booking from it.
type ConfirmedHold struct {
	VoyageID string
	Cabins   []BookedCabins // one entry per cabin class, in class ID order
}

// BookedCabins is a number of cabins of one class.
type BookedCabins struct {
	CabinClassID string
	Cabins       int32
}

// ConfirmHold moves the cabins of the customer's active hold from held to booked, marks the hold confirmed, and
// returns what it covered.
//
// It runs inside the caller's transaction: q must be bound to it (q.WithTx(tx)), and the caller commits after writing
// the booking. After any error the caller must roll back, because part of the changes may have been made. Both IDs
// must be valid UUIDs.
func ConfirmHold(ctx context.Context, q *db.Queries, customerID, holdID string) (ConfirmedHold, error) {
	hold, err := q.LockHold(ctx, db.LockHoldParams{ID: holdID, CustomerID: customerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfirmedHold{}, ErrHoldNotFound
	}
	if err != nil {
		return ConfirmedHold{}, fmt.Errorf("lock hold %s: %w", holdID, err)
	}
	switch {
	case hold.Status == "confirmed":
		return ConfirmedHold{}, ErrHoldConfirmed
	case hold.Status != "active" || hold.Expired: // released, or its time is up and the hold-expiry loop is late
		return ConfirmedHold{}, ErrHoldExpired
	}

	// The voyage may have been cancelled, or have left, since the hold was placed.
	voyage, err := q.GetVoyageForHold(ctx, hold.VoyageID)
	if err != nil {
		return ConfirmedHold{}, fmt.Errorf("get voyage of hold %s: %w", holdID, err)
	}
	if voyageClosed(voyage) {
		return ConfirmedHold{}, ErrVoyageClosed
	}

	treks, err := q.ListHoldTreks(ctx, holdID)
	if err != nil {
		return ConfirmedHold{}, fmt.Errorf("list treks of hold %s: %w", holdID, err)
	}
	if len(treks) > 0 {
		return ConfirmedHold{}, ErrHoldHasTreks
	}

	// The counters, in class ID order like everywhere (placeHold says why).
	rows, err := q.ListHoldCabins(ctx, holdID)
	if err != nil {
		return ConfirmedHold{}, fmt.Errorf("list cabins of hold %s: %w", holdID, err)
	}
	confirmed := ConfirmedHold{VoyageID: hold.VoyageID, Cabins: make([]BookedCabins, len(rows))}
	for i, r := range rows {
		changed, err := q.BookHeldCabins(ctx, db.BookHeldCabinsParams{
			N: r.Cabins, VoyageID: hold.VoyageID, CabinClassID: r.CabinClassID,
		})
		if err != nil {
			return ConfirmedHold{}, fmt.Errorf("book cabins of hold %s: %w", holdID, err)
		}
		if changed != 1 {
			return ConfirmedHold{}, fmt.Errorf("book cabins of hold %s: no counter for cabin class %s", holdID, r.CabinClassID)
		}
		confirmed.Cabins[i] = BookedCabins{CabinClassID: r.CabinClassID, Cabins: r.Cabins}
	}

	changed, err := q.MarkHoldConfirmed(ctx, holdID)
	if err != nil {
		return ConfirmedHold{}, fmt.Errorf("confirm hold %s: %w", holdID, err)
	}
	if changed != 1 { // can't happen while LockHold's lock works; if it does, don't book the cabins twice
		return ConfirmedHold{}, fmt.Errorf("confirm hold %s: no longer active", holdID)
	}
	return confirmed, nil
}
