// GetVoyage: one voyage by its ID.

package catalog

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/przemekulik/boldly/engine/internal/db"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

func (s *Service) GetVoyage(
	ctx context.Context,
	req *connect.Request[catalogv1.GetVoyageRequest],
) (*connect.Response[catalogv1.GetVoyageResponse], error) {
	id := req.Msg.GetId()
	// Reject malformed IDs here, so the database only ever sees valid UUIDs.
	if err := new(pgtype.UUID).Scan(id); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("voyage id %q is not a UUID", id))
	}
	row, err := s.q.GetVoyage(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("voyage %q not found", id))
	}
	if err != nil {
		return nil, internal(err)
	}
	voyages, err := s.toVoyages(ctx, []db.ListVoyagesRow{db.ListVoyagesRow(row)})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&catalogv1.GetVoyageResponse{Voyage: voyages[0]}), nil
}
