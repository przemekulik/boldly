// GetVoyageAvailability: cabins left per cabin class, and places left per trek, of one voyage.

package inventory

import (
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgtype"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// GetVoyageAvailability returns the cabins left per cabin class of one voyage, in the ship's order, and the places
// left per trek, soonest first.
func (s *Service) GetVoyageAvailability(
	ctx context.Context,
	req *connect.Request[inventoryv1.GetVoyageAvailabilityRequest],
) (*connect.Response[inventoryv1.GetVoyageAvailabilityResponse], error) {
	id := req.Msg.GetVoyageId()
	// Reject malformed IDs here, so the database only ever sees valid UUIDs.
	if err := new(pgtype.UUID).Scan(id); err != nil {
		return nil, s.errs.Reject(ctx, "voyage_id is not a UUID", fmt.Errorf("voyage id %q is not a UUID", id))
	}
	rows, err := s.q.ListVoyageAvailability(ctx, id)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("list voyage availability: %w", err))
	}
	// No rows: either the voyage doesn't exist, or its ship has no cabin classes. Only the first is an error.
	if len(rows) == 0 {
		exists, err := s.q.VoyageExists(ctx, id)
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("voyage exists: %w", err))
		}
		if !exists {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("voyage %q not found", id))
		}
	}

	out := make([]*inventoryv1.CabinAvailability, len(rows))
	for i, r := range rows {
		out[i] = &inventoryv1.CabinAvailability{CabinClassId: r.CabinClassID, CabinsLeft: r.CabinsLeft}
	}

	trekRows, err := s.q.ListTrekAvailability(ctx, id)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("list trek availability: %w", err))
	}
	treks := make([]*inventoryv1.TrekAvailability, len(trekRows))
	for i, r := range trekRows {
		treks[i] = &inventoryv1.TrekAvailability{TrekId: r.TrekID, PlacesLeft: r.PlacesLeft}
	}
	return connect.NewResponse(&inventoryv1.GetVoyageAvailabilityResponse{CabinClasses: out, Treks: treks}), nil
}
