// releaseExpiredHold: gives the cabins and trek places of one expired hold back (ADR 0012 rule 2).

package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/outbox"
)

// releaseExpiredHold releases one hold whose time is up, in one transaction: its cabins, its treks, its status, the
// audit record and the event are saved together or not at all. It leaves out the holds in skip.
//
// It returns the ID of the hold it worked on, also together with an error, so the caller knows which hold failed.
// An empty ID means it worked on none: nothing is left to release or, with an error, it didn't get as far as
// picking one.
//
// Its errors are plain ones, not answers for a client as in placeHold: no client asked for this.
func releaseExpiredHold(ctx context.Context, pool *pgxpool.Pool, skip []string) (string, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin: %w", err)
	}
	// Undoes everything on any early return below; does nothing after the commit.
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx) // the queries, inside this transaction

	hold, err := q.LockExpiredHold(ctx, skip)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil // nothing to release, which is no error
	}
	if err != nil {
		return "", fmt.Errorf("lock expired hold: %w", err)
	}

	// The counters: cabins in class ID order, then treks in trek ID order (the queries' ORDER BY). placeHold locks
	// them in the same order, so a release and a new hold can't end up waiting for each other forever (a deadlock).
	cabins, err := q.ListHoldCabins(ctx, hold.ID)
	if err != nil {
		return hold.ID, fmt.Errorf("list cabins of hold %s: %w", hold.ID, err)
	}
	for _, c := range cabins {
		changed, err := q.ReleaseCabins(ctx, db.ReleaseCabinsParams{
			N: c.Cabins, VoyageID: hold.VoyageID, CabinClassID: c.CabinClassID,
		})
		if err != nil {
			return hold.ID, fmt.Errorf("release cabins of hold %s: %w", hold.ID, err)
		}
		if changed != 1 {
			return hold.ID, fmt.Errorf("release cabins of hold %s: no counter for cabin class %s", hold.ID, c.CabinClassID)
		}
	}

	treks, err := q.ListHoldTreks(ctx, hold.ID)
	if err != nil {
		return hold.ID, fmt.Errorf("list treks of hold %s: %w", hold.ID, err)
	}
	for _, t := range treks {
		changed, err := q.ReleaseTrekPlaces(ctx, db.ReleaseTrekPlacesParams{N: t.Places, TrekID: t.TrekID})
		if err != nil {
			return hold.ID, fmt.Errorf("release trek places of hold %s: %w", hold.ID, err)
		}
		if changed != 1 {
			return hold.ID, fmt.Errorf("release trek places of hold %s: no counter for trek %s", hold.ID, t.TrekID)
		}
	}

	changed, err := q.ReleaseHold(ctx, hold.ID)
	if err != nil {
		return hold.ID, fmt.Errorf("release hold %s: %w", hold.ID, err)
	}
	if changed != 1 { // can't happen while LockExpiredHold's lock works; if it does, don't give anything back twice
		return hold.ID, fmt.Errorf("release hold %s: no longer active", hold.ID)
	}

	// The record of who did it (ADR 0007: the engine itself) and the event for subscribers (ADR 0013).
	subject := "hold:" + hold.ID
	if err := audit.WriteByEngine(ctx, q, "hold-expiry", "hold.release", subject); err != nil {
		return hold.ID, err
	}
	if err := outbox.Add(ctx, q, "hold.released", subject, newHoldReleased(hold, cabins, treks)); err != nil {
		return hold.ID, err
	}

	if err := tx.Commit(ctx); err != nil {
		return hold.ID, fmt.Errorf("commit release of hold %s: %w", hold.ID, err)
	}
	return hold.ID, nil
}

// holdReleased is the content of a hold.released event as the outbox stores it, with the field names of holdPlaced.
type holdReleased struct {
	HoldID     string            `json:"holdId"`
	CustomerID string            `json:"customerId"`
	VoyageID   string            `json:"voyageId"`
	Cabins     []holdEventCabins `json:"cabins"`
	Treks      []holdEventTrek   `json:"treks"`
}

func newHoldReleased(
	hold db.LockExpiredHoldRow, cabinRows []db.ListHoldCabinsRow, trekRows []db.ListHoldTreksRow,
) holdReleased {
	cabins := make([]holdEventCabins, len(cabinRows))
	for i, r := range cabinRows {
		cabins[i] = holdEventCabins{CabinClassID: r.CabinClassID, Cabins: r.Cabins}
	}
	treks := make([]holdEventTrek, len(trekRows))
	for i, r := range trekRows {
		treks[i] = holdEventTrek{TrekID: r.TrekID, Places: r.Places}
	}
	return holdReleased{
		HoldID: hold.ID, CustomerID: hold.CustomerID, VoyageID: hold.VoyageID, Cabins: cabins, Treks: treks,
	}
}
