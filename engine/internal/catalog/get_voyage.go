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
	"github.com/przemekulik/boldly/engine/internal/language"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// GetVoyage returns one voyage, with its starship and itinerary, by its ID.
func (s *Service) GetVoyage(
	ctx context.Context,
	req *connect.Request[catalogv1.GetVoyageRequest],
) (*connect.Response[catalogv1.GetVoyageResponse], error) {
	id := req.Msg.GetId() // req.Msg is the request message from catalog.proto
	// Reject malformed IDs here, so the database only ever sees valid UUIDs.
	// Scan tries to read id as a UUID; only its error matters here, the UUID itself is thrown away.
	if err := new(pgtype.UUID).Scan(id); err != nil {
		return nil, s.errs.Reject(ctx, "id is not a UUID", fmt.Errorf("voyage id %q is not a UUID", id))
	}
	row, err := s.q.GetVoyage(ctx, id)
	// The database reports "nothing found" as an error, so this check must come before the general one below.
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("voyage %q not found", id))
	}
	// Any other error is our fault: the client gets a generic answer, the real error goes to our log.
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("get voyage: %w", err))
	}
	lang := language.Choose(req.Header().Get("Accept-Language"))
	// toVoyages adds the itinerary (a second database query, which can also fail). It is shared with
	// ListVoyages, so it works on lists: we pass a list of one (the row converted to ListVoyages' row
	// type, which has the same fields) and take the only voyage out below, as voyages[0].
	voyages, err := s.toVoyages(ctx, []db.ListVoyagesRow{db.ListVoyagesRow(row)}, lang)
	if err != nil {
		return nil, s.errs.Hide(ctx, err)
	}
	res := connect.NewResponse(&catalogv1.GetVoyageResponse{Voyage: voyages[0]})
	res.Header().Set("Content-Language", lang) // says which language we chose (ADR 0021)
	return res, nil
}
