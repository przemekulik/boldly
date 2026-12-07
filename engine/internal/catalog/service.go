// The Service type, which answers the CatalogService calls defined in
// proto/boldly/catalog/v1/catalog.proto, and the pieces those calls share.

package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// Service answers CatalogService calls from the database.
type Service struct {
	q              *db.Queries
	appLogger      *slog.Logger // for errors that are our fault ("kind":"app")
	securityLogger *slog.Logger // for input we refuse ("kind":"security")
}

// NewService returns a Service that reads from the database through q and writes its log lines to logger. Whoever
// creates the Service decides where they go (stdout in the engine, memory in tests); the Service adds the kind.
func NewService(q *db.Queries, logger *slog.Logger) *Service {
	return &Service{
		q:              q,
		appLogger:      logger.With("kind", "app"),
		securityLogger: logger.With("kind", "security"),
	}
}

// Compile-time check that Service implements the generated interface.
var _ catalogv1connect.CatalogServiceHandler = (*Service)(nil)

// --- Helpers ---

// toVoyages turns database rows into API messages, loading all itineraries in one query.
func (s *Service) toVoyages(ctx context.Context, rows []db.ListVoyagesRow) ([]*catalogv1.Voyage, error) {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.Voyage.ID
	}
	portCalls, err := s.q.ListPortCalls(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list port calls: %w", err) // say which query failed; %w keeps the original error inside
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

// logAndHide is for errors that are our fault, not the client's: it writes the real error to our log
// and returns a generic one, so details about our system never reach clients. ctx is the request's, like every
// function on a request's path receives it.
func (s *Service) logAndHide(ctx context.Context, err error) error {
	s.appLogger.ErrorContext(ctx, "request failed", "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

// logAndReject is for input the client got wrong: it writes one security line (ADR 0007, input.rejected) with a
// fixed reason, and returns err to the client as "invalid argument". The reason never holds the client's value:
// that can be anything, including personal data, and doesn't belong in our log.
func (s *Service) logAndReject(ctx context.Context, reason string, err error) error {
	s.securityLogger.WarnContext(ctx, "input rejected", "event", "input.rejected", "reason", reason)
	return connect.NewError(connect.CodeInvalidArgument, err)
}
