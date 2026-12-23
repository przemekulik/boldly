// PlaceHold: claims cabins on one voyage for a while, all or nothing (ADR 0012).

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
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	"github.com/przemekulik/boldly/engine/internal/outbox"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// PlaceHold claims the asked cabins for the customer in the call's headers, until the hold expires.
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
// hold, its cabins, the counters, the audit record and the event) or nothing is. Every error it returns is ready for
// the client.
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
		TtlSeconds:     s.holdTTL.Seconds(),
	})
	if errors.Is(err, pgx.ErrNoRows) { // the key was used before (InsertHold in engine/queries/inventory.sql)
		return s.replay(ctx, q, c, in)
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

	// The counters, in the claims' order (sorted by class ID): two holds wanting the same classes lock their rows
	// in the same order, so neither can end up waiting for the other forever (a deadlock).
	for _, cl := range in.claims {
		changed, err := q.ClaimCabins(ctx, db.ClaimCabinsParams{N: cl.cabins, VoyageID: in.voyageID, CabinClassID: cl.cabinClassID})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("claim cabins: %w", err))
		}
		if changed == 0 { // not enough left; returning rolls back the classes already claimed too
			return nil, connect.NewError(connect.CodeFailedPrecondition,
				fmt.Errorf("not enough cabins left of cabin class %q", cl.cabinClassID))
		}
		err = q.InsertHoldCabin(ctx, db.InsertHoldCabinParams{HoldID: row.ID, CabinClassID: cl.cabinClassID, Cabins: cl.cabins})
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("insert hold cabin: %w", err))
		}
	}

	// The record of who did it (ADR 0007) and the event for subscribers (ADR 0013), in the same transaction.
	subject := "hold:" + row.ID
	if err := audit.Write(ctx, q, c, "hold.place", subject); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	if err := outbox.Add(ctx, q, "hold.placed", subject, newHoldPlaced(row.ID, c.CustomerID, in, row.ExpiresAt)); err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("commit: %w", err))
	}
	return toHold(row.ID, in.voyageID, in.claims, row.ExpiresAt), nil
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

// replay answers a retry: the hold this customer's key made before, if the request is the same as then. It writes
// nothing (the transaction is rolled back), so a retry leaves no second audit record or event.
func (s *Service) replay(ctx context.Context, q *db.Queries, c caller.Caller, in holdInput) (*inventoryv1.Hold, error) {
	first, err := q.GetHoldByKey(ctx, db.GetHoldByKeyParams{CustomerID: c.CustomerID, IdempotencyKey: in.key})
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get hold by key: %w", err))
	}
	rows, err := q.ListHoldCabins(ctx, first.ID)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("list hold cabins: %w", err))
	}
	claims := make([]claim, len(rows))
	for i, r := range rows {
		claims[i] = claim{cabinClassID: r.CabinClassID, cabins: r.Cabins}
	}

	// Both lists are sorted by class ID (readPlaceHold and the query's ORDER BY), so equal requests give equal lists.
	if first.VoyageID != in.voyageID || !slices.Equal(claims, in.claims) {
		return nil, connect.NewError(connect.CodeAlreadyExists,
			errors.New("idempotency_key was already used for a different request"))
	}
	return toHold(first.ID, first.VoyageID, claims, first.ExpiresAt), nil
}

// toHold builds the hold as the contract describes it.
func toHold(id, voyageID string, claims []claim, expiresAt time.Time) *inventoryv1.Hold {
	cabins := make([]*inventoryv1.CabinClaim, len(claims))
	for i, cl := range claims {
		cabins[i] = &inventoryv1.CabinClaim{CabinClassId: cl.cabinClassID, Cabins: cl.cabins}
	}
	return &inventoryv1.Hold{
		Id:           id,
		VoyageId:     voyageID,
		Cabins:       cabins,
		ExpiresAt:    timestamppb.New(expiresAt),
		ExpiresAtGsd: gsd.Format(expiresAt),
	}
}

// holdPlaced is the content of a hold.placed event as the outbox stores it. The outbox is the engine's own record;
// which fields each subscriber gets, the customer ID included, is decided when events are published (ADR 0013,
// phase 8). The json tags give the field names in the event.
type holdPlaced struct {
	HoldID     string            `json:"holdId"`
	CustomerID string            `json:"customerId"`
	VoyageID   string            `json:"voyageId"`
	Cabins     []holdEventCabins `json:"cabins"`
	ExpiresAt  time.Time         `json:"expiresAt"`
}

// holdEventCabins is one cabin class in a hold event (hold.placed, hold.released).
type holdEventCabins struct {
	CabinClassID string `json:"cabinClassId"`
	Cabins       int32  `json:"cabins"`
}

func newHoldPlaced(holdID, customerID string, in holdInput, expiresAt time.Time) holdPlaced {
	cabins := make([]holdEventCabins, len(in.claims))
	for i, cl := range in.claims {
		cabins[i] = holdEventCabins{CabinClassID: cl.cabinClassID, Cabins: cl.cabins}
	}
	return holdPlaced{HoldID: holdID, CustomerID: customerID, VoyageID: in.voyageID, Cabins: cabins, ExpiresAt: expiresAt}
}
