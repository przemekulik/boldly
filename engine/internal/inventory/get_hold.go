// GetHold: shows a customer their hold, and records that it was read (ADR 0007).

package inventory

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/przemekulik/boldly/engine/internal/audit"
	"github.com/przemekulik/boldly/engine/internal/db"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// GetHold gives the hold with this ID to the customer in the call's headers.
func (s *Service) GetHold(
	ctx context.Context,
	req *connect.Request[inventoryv1.GetHoldRequest],
) (*connect.Response[inventoryv1.GetHoldResponse], error) {
	c, err := caller.FromHeader(req.Header())
	if err != nil {
		return nil, s.errs.RejectCaller(ctx, "no valid caller", err)
	}
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		err := errors.New("id is not a UUID") // a fixed reason, without the client's value
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}

	hold, err := s.getHold(ctx, c, id.String())
	if err != nil {
		return nil, err // already an answer for the client (a connect error)
	}
	return connect.NewResponse(&inventoryv1.GetHoldResponse{Hold: hold}), nil
}

// getHold reads the hold and writes the audit record in one transaction. It returns the hold only after the commit: a
// hold whose record can't be saved is not shown. Every error it returns is ready for the client.
func (s *Service) getHold(ctx context.Context, c caller.Caller, id string) (*inventoryv1.Hold, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("begin: %w", err))
	}
	defer func() { _ = tx.Rollback(ctx) }() // does nothing after the commit
	q := s.q.WithTx(tx)                     // the same queries, but inside this transaction

	row, err := q.GetHold(ctx, db.GetHoldParams{ID: id, CustomerID: c.CustomerID})
	if errors.Is(err, pgx.ErrNoRows) {
		// No audit record: nothing personal was shown.
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("hold %q not found", id))
	}
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get hold: %w", err))
	}
	holds, err := readContents(ctx, q, row.ID, row.Currency)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}

	if err := s.recordRead(ctx, tx, c, row.ID); err != nil {
		return nil, err
	}
	return toHold(row.ID, row.VoyageID, holds, row.ExpiresAt, visibleStatus(row.Status, row.Expired)), nil
}

// recordRead writes the audit record of a customer reading their hold and commits the transaction. The caller shows
// the hold only if this succeeds. Every error it returns is ready for the client.
func (s *Service) recordRead(ctx context.Context, tx pgx.Tx, c caller.Caller, holdID string) error {
	if err := audit.Write(ctx, s.q.WithTx(tx), c, "hold.read", "hold:"+holdID); err != nil {
		return s.errs.Hide(ctx, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.errs.Hide(ctx, fmt.Errorf("commit: %w", err))
	}
	return nil
}
