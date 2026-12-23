// PlaceHold: claims cabins and trek places on one voyage for a while, all or nothing (ADR 0012, ADR 0019), at
// today's prices (ADR 0020).

package inventory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/outbox"
	"github.com/przemekulik/boldly/engine/internal/pricing"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// PlaceHold claims the asked cabins and trek places for the customer in the call's headers, until the hold expires.
func (s *Service) PlaceHold(
	ctx context.Context,
	req *connect.Request[inventoryv1.PlaceHoldRequest],
) (*connect.Response[inventoryv1.PlaceHoldResponse], error) {
	// Who is asking, from the headers the adapter set (internal/caller).
	c, err := caller.FromHeader(req.Header())
	if err != nil {
		return nil, s.errs.RejectCaller(ctx, "no valid caller", err)
	}
	// The request's form; its error message is a fixed reason, so it serves as the log's reason too.
	in, err := readPlaceHold(req.Msg)
	if err != nil {
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	hold, err := s.placeHold(ctx, c, in)
	if err != nil {
		return nil, err // already an answer for the client (a connect error)
	}
	return connect.NewResponse(&inventoryv1.PlaceHoldResponse{Hold: hold}), nil
}

// placeHold does all the database work of PlaceHold in one transaction: either everything it writes is saved (the
// hold, its cabins and treks, the counters, the audit record and the event) or nothing is. Every error it returns is
// ready for the client.
func (s *Service) placeHold(ctx context.Context, c caller.Caller, in holdInput) (*inventoryv1.Hold, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("begin: %w", err))
	}
	// Rollback undoes everything when there was no commit (any early return below), and does nothing after one;
	// its error only says which.
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx) // the same queries, but inside this transaction

	// The voyage must exist before anything else: the hold row points to it.
	voyage, err := q.GetVoyageForHold(ctx, in.voyageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("voyage %q not found", in.voyageID))
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get voyage: %w", err))
	}

	// The hold row first, before any other check: if this customer used the key before, this is a retry, and a
	// retry gets the first answer even if the voyage has changed since (ADR 0012 rule 3).
	row, err := q.InsertHold(ctx, db.InsertHoldParams{
		CustomerID:     c.CustomerID,
		VoyageID:       in.voyageID,
		IdempotencyKey: in.key,
		Currency:       in.currency,
		TtlSeconds:     s.holdTTL.Seconds(),
	})
	if errors.Is(err, pgx.ErrNoRows) { // the key was used before (InsertHold in engine/queries/inventory.sql)
		return s.replay(ctx, tx, c, in)
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" {
		// 23503, foreign_key_violation: the voyage exists, so it is the customer who doesn't.
		return nil, s.errs.RejectCaller(ctx, "unknown customer", errors.New("unknown customer"))
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("insert hold: %w", err))
	}

	if voyageClosed(voyage) {
		return nil, connect.NewError(connect.CodeFailedPrecondition,
			fmt.Errorf("voyage %q can no longer be held", in.voyageID))
	}

	// Every class asked for must be on this voyage's ship.
	classIDs := make([]string, len(in.claims))
	for i, cl := range in.claims {
		classIDs[i] = cl.cabinClassID
	}
	n, err := q.CountVoyageCabinClasses(ctx, db.CountVoyageCabinClassesParams{VoyageID: in.voyageID, CabinClassIds: classIDs})
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("count cabin classes: %w", err))
	}
	if int(n) != len(in.claims) {
		err := errors.New("a cabin class is not on this voyage")
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}
	// And every trek must be on this voyage.
	trekIDs := make([]string, len(in.treks))
	for i, t := range in.treks {
		trekIDs[i] = t.trekID
	}
	n, err = q.CountVoyageTreks(ctx, db.CountVoyageTreksParams{VoyageID: in.voyageID, TrekIds: trekIDs})
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("count treks: %w", err))
	}
	if int(n) != len(in.treks) {
		err := errors.New("a trek is not on this voyage")
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	// Today's prices, asked once: from here on only what the hold keeps counts (ADR 0020 rule 3).
	prices, err := pricing.Lookup(ctx, q, in.voyageID, in.currency, classIDs, trekIDs)
	if err != nil { // a missing price too: our mistake, and nothing is held without one
		return nil, s.errs.Hide(ctx, err)
	}
	holds := priced(in, prices)

	// The counters, in the claims' order (sorted by class ID): two holds wanting the same classes lock their rows
	// in the same order, so neither can end up waiting for the other forever (a deadlock).
	for _, cl := range holds.cabins {
		changed, err := q.ClaimCabins(ctx, db.ClaimCabinsParams{N: cl.cabins, VoyageID: in.voyageID, CabinClassID: cl.cabinClassID})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("claim cabins: %w", err))
		}
		if changed == 0 { // not enough left; returning rolls back the classes already claimed too
			// shortcut: the class is named only in the message, not in a field a program can read (#26); same for treks.
			return nil, connect.NewError(connect.CodeFailedPrecondition,
				fmt.Errorf("not enough cabins left of cabin class %q", cl.cabinClassID))
		}
		err = q.InsertHoldCabin(ctx, db.InsertHoldCabinParams{
			HoldID: row.ID, CabinClassID: cl.cabinClassID, Cabins: cl.cabins, Price: cl.price,
		})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("insert hold cabin: %w", err))
		}
	}

	// Always after the cabins: a fixed order between the two kinds of counters prevents deadlocks too.
	if err := s.claimTreks(ctx, q, row.ID, holds.treks); err != nil {
		return nil, err
	}

	// The record of who did it (ADR 0007) and the event for subscribers (ADR 0013), in the same transaction.
	subject := "hold:" + row.ID
	if err := audit.Write(ctx, q, c, "hold.place", subject); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	event := newHoldPlaced(row.ID, c.CustomerID, in.voyageID, holds, row.ExpiresAt)
	if err := outbox.Add(ctx, q, "hold.placed", subject, event); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("commit: %w", err))
	}
	return toHold(row.ID, in.voyageID, holds, row.ExpiresAt, inventoryv1.HoldStatus_HOLD_STATUS_ACTIVE), nil
}

// priced puts each claim together with its price. pricing.Lookup made sure that every one has a price.
func priced(in holdInput, prices pricing.Prices) contents {
	c := contents{
		currency: in.currency, cabins: make([]heldCabins, len(in.claims)), treks: make([]heldTrek, len(in.treks)),
	}
	for i, cl := range in.claims {
		c.cabins[i] = heldCabins{claim: cl, price: prices.Cabins[cl.cabinClassID]}
	}
	for i, t := range in.treks {
		c.treks[i] = heldTrek{trekClaim: t, price: prices.Treks[t.trekID]}
	}
	return c
}

// claimTreks claims the places of a hold whose cabins are already saved, because they decide how many places it may
// have on one trek. Every error it returns is ready for the client.
func (s *Service) claimTreks(ctx context.Context, q *db.Queries, holdID string, treks []heldTrek) error {
	if len(treks) == 0 {
		return nil
	}
	room, err := q.CountHoldGuestRoom(ctx, holdID)
	if err != nil {
		return s.errs.Hide(ctx, fmt.Errorf("count guest room: %w", err))
	}
	for _, t := range treks {
		if int64(t.places) > room {
			err := errors.New("more places on a trek than the cabins have room for")
			return s.errs.Reject(ctx, err.Error(), err)
		}
		changed, err := q.ClaimTrekPlaces(ctx, db.ClaimTrekPlacesParams{N: t.places, TrekID: t.trekID})
		if err != nil {
			return s.errs.Hide(ctx, fmt.Errorf("claim trek places: %w", err))
		}
		if changed == 0 { // not enough left; the cabins are given up too, when placeHold rolls back
			return connect.NewError(connect.CodeFailedPrecondition,
				fmt.Errorf("not enough places left on trek %q", t.trekID))
		}
		err = q.InsertHoldTrek(ctx, db.InsertHoldTrekParams{
			HoldID: holdID, TrekID: t.trekID, Places: t.places, Price: t.price,
		})
		if err != nil {
			return s.errs.Hide(ctx, fmt.Errorf("insert hold trek: %w", err))
		}
	}
	return nil
}

// voyageClosed says whether a voyage can no longer be held or booked: Boldly cancelled it, or it has departed.
func voyageClosed(v db.GetVoyageForHoldRow) bool {
	return v.Status == "cancelled" || voyageDeparted(v)
}

// voyageDeparted says whether the ship has left. Nothing changes the status when it does, so the departure time
// counts too.
func voyageDeparted(v db.GetVoyageForHoldRow) bool {
	return v.Status == "completed" || !v.DepartsAt.After(time.Now())
}

// replay answers a retry: the hold this customer's key made before, as it is now, if the request is the same as
// then. It changes nothing and adds no event, but the answer shows personal data, so it is recorded as a read.
func (s *Service) replay(ctx context.Context, tx pgx.Tx, c caller.Caller, in holdInput) (*inventoryv1.Hold, error) {
	q := s.q.WithTx(tx)
	first, err := q.GetHoldByKey(ctx, db.GetHoldByKeyParams{CustomerID: c.CustomerID, IdempotencyKey: in.key})
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get hold by key: %w", err))
	}
	holds, err := readContents(ctx, q, first.ID, first.Currency)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	// The saved lists and the request's are sorted by ID (the queries' ORDER BY and readPlaceHold), so equal requests
	// give equal lists. Prices are not compared: they are ours, not the request's, and may have changed since.
	sameCabins := slices.EqualFunc(holds.cabins, in.claims, func(h heldCabins, c claim) bool { return h.claim == c })
	sameTreks := slices.EqualFunc(holds.treks, in.treks, func(h heldTrek, t trekClaim) bool { return h.trekClaim == t })
	if first.VoyageID != in.voyageID || first.Currency != in.currency || !sameCabins || !sameTreks {
		return nil, connect.NewError(connect.CodeAlreadyExists,
			errors.New("idempotency_key was already used for a different request"))
	}
	if err := s.recordRead(ctx, tx, c, first.ID); err != nil {
		return nil, err
	}
	status := visibleStatus(first.Status, first.Expired)
	return toHold(first.ID, first.VoyageID, holds, first.ExpiresAt, status), nil
}

// holdPlaced is the content of a hold.placed event as the outbox stores it. The outbox is the engine's own record;
// which fields each subscriber gets, the customer ID included, is decided when events are published (ADR 0013,
// phase 8). The json tags give the field names in the event.
type holdPlaced struct {
	HoldID     string             `json:"holdId"`
	CustomerID string             `json:"customerId"`
	VoyageID   string             `json:"voyageId"`
	Currency   string             `json:"currency"` // of the prices below
	Cabins     []holdPlacedCabins `json:"cabins"`
	Treks      []holdPlacedTrek   `json:"treks"` // [] if none
	ExpiresAt  time.Time          `json:"expiresAt"`
}

// holdPlacedCabins is one cabin class in hold.placed, with the price of one cabin in hundredths. In the JSON, the
// embedded struct's fields stand next to price.
type holdPlacedCabins struct {
	holdEventCabins
	Price int64 `json:"price"`
}

// holdPlacedTrek is the places on one trek in hold.placed, with the price of one place in hundredths.
type holdPlacedTrek struct {
	holdEventTrek
	Price int64 `json:"price"`
}

// holdEventCabins is one cabin class in a hold event (hold.placed, hold.released).
type holdEventCabins struct {
	CabinClassID string `json:"cabinClassId"`
	Cabins       int32  `json:"cabins"`
}

// holdEventTrek is the places on one trek in a hold event.
type holdEventTrek struct {
	TrekID string `json:"trekId"`
	Places int32  `json:"places"`
}

func newHoldPlaced(holdID, customerID, voyageID string, holds contents, expiresAt time.Time) holdPlaced {
	cabins := make([]holdPlacedCabins, len(holds.cabins))
	for i, c := range holds.cabins {
		cabins[i] = holdPlacedCabins{holdEventCabins{CabinClassID: c.cabinClassID, Cabins: c.cabins}, c.price}
	}
	treks := make([]holdPlacedTrek, len(holds.treks))
	for i, t := range holds.treks {
		treks[i] = holdPlacedTrek{holdEventTrek{TrekID: t.trekID, Places: t.places}, t.price}
	}
	return holdPlaced{
		HoldID: holdID, CustomerID: customerID, VoyageID: voyageID,
		Currency: holds.currency, Cabins: cabins, Treks: treks, ExpiresAt: expiresAt,
	}
}
