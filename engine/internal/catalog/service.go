// Package catalog implements the Catalog bounded context: what Boldly sells.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// Service answers CatalogService calls from the database.
type Service struct {
	q *db.Queries
}

func NewService(q *db.Queries) *Service { return &Service{q: q} }

// Compile-time check that Service implements the generated interface.
var _ catalogv1connect.CatalogServiceHandler = (*Service)(nil)

const (
	defaultPageSize = 20  // when the client sends page_size 0
	maxPageSize     = 100 // larger requests are reduced to this
)

func (s *Service) ListVoyages(
	ctx context.Context,
	req *connect.Request[catalogv1.ListVoyagesRequest],
) (*connect.Response[catalogv1.ListVoyagesResponse], error) {
	size := req.Msg.GetPageSize()
	switch {
	case size < 0:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("page_size must not be negative"))
	case size == 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}
	after, err := decodePageToken(req.Msg.GetPageToken())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	// Ask for one voyage more than the page holds: if it comes back, there is a next page.
	rows, err := s.q.ListVoyages(ctx, db.ListVoyagesParams{
		AfterDepartsAt: after.departsAt,
		AfterID:        after.id,
		PageSize:       size + 1,
	})
	if err != nil {
		return nil, internal(err)
	}
	nextPageToken := "" // empty = this is the last page
	if len(rows) > int(size) {
		rows = rows[:size] // drop the extra voyage; it starts the next page
		last := rows[len(rows)-1].Voyage
		nextPageToken = encodePageToken(pagePosition{departsAt: last.DepartsAt, id: last.ID})
	}

	voyages, err := s.toVoyages(ctx, rows)
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&catalogv1.ListVoyagesResponse{Voyages: voyages, NextPageToken: nextPageToken}), nil
}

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

// toVoyages turns database rows into API messages, loading all itineraries in one query.
func (s *Service) toVoyages(ctx context.Context, rows []db.ListVoyagesRow) ([]*catalogv1.Voyage, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.Voyage.ID
	}
	portCalls, err := s.q.ListPortCalls(ctx, ids)
	if err != nil {
		return nil, err
	}
	itineraries := map[string][]*catalogv1.PortCall{}
	for _, p := range portCalls {
		itineraries[p.VoyageID] = append(itineraries[p.VoyageID], &catalogv1.PortCall{
			Destination: &catalogv1.Destination{
				Id:   p.Destination.ID,
				Name: p.Destination.Name,
				Kind: catalogv1.DestinationKind(catalogv1.DestinationKind_value["DESTINATION_KIND_"+strings.ToUpper(p.Destination.Kind)]),
			},
			ArrivesAt:    timestamppb.New(p.ArrivesAt),
			ArrivesAtGsd: gsd.Format(p.ArrivesAt),
			DepartsAt:    timestamppb.New(p.DepartsAt),
			DepartsAtGsd: gsd.Format(p.DepartsAt),
		})
	}

	out := make([]*catalogv1.Voyage, len(rows))
	for i, r := range rows {
		v := r.Voyage
		out[i] = &catalogv1.Voyage{
			Id:   v.ID,
			Name: v.Name,
			Starship: &catalogv1.Starship{
				Id:       r.Starship.ID,
				Name:     r.Starship.Name,
				Registry: r.Starship.Registry,
			},
			DepartsAt:    timestamppb.New(v.DepartsAt),
			DepartsAtGsd: gsd.Format(v.DepartsAt),
			ReturnsAt:    timestamppb.New(v.ReturnsAt),
			ReturnsAtGsd: gsd.Format(v.ReturnsAt),
			// "delayed" → VOYAGE_STATUS_DELAYED; an unknown value becomes UNSPECIFIED (0).
			Status:    catalogv1.VoyageStatus(catalogv1.VoyageStatus_value["VOYAGE_STATUS_"+strings.ToUpper(v.Status)]),
			Itinerary: itineraries[v.ID],
		}
	}
	return out, nil
}

// internal logs the real error and returns a generic one, so database details never reach clients.
func internal(err error) error {
	log.Printf("catalog: %v", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}
