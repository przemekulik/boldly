// Package catalog implements the Catalog bounded context: what Boldly sells.
package catalog

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/gsd"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// Service answers CatalogService calls.
// shortcut: serves one hard-coded voyage; reads from Postgres in step 5c.
type Service struct{}

// Compile-time check that Service implements the generated interface.
var _ catalogv1connect.CatalogServiceHandler = (*Service)(nil)

func (s *Service) ListVoyages(
	ctx context.Context,
	req *connect.Request[catalogv1.ListVoyagesRequest],
) (*connect.Response[catalogv1.ListVoyagesResponse], error) {
	res := &catalogv1.ListVoyagesResponse{Voyages: []*catalogv1.Voyage{demoVoyage()}}
	return connect.NewResponse(res), nil
}

func (s *Service) GetVoyage(
	ctx context.Context,
	req *connect.Request[catalogv1.GetVoyageRequest],
) (*connect.Response[catalogv1.GetVoyageResponse], error) {
	v := demoVoyage()
	if req.Msg.GetId() != v.GetId() {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("voyage %q not found", req.Msg.GetId()))
	}
	return connect.NewResponse(&catalogv1.GetVoyageResponse{Voyage: v}), nil
}

func demoVoyage() *catalogv1.Voyage {
	departs := time.Now().UTC().AddDate(0, 0, 14)
	returns := departs.AddDate(0, 0, 10)
	return &catalogv1.Voyage{
		Id:   "00000003-0000-7000-8000-000000000002",
		Name: "Tau Ceti Frontier Expedition",
		Starship: &catalogv1.Starship{
			Id:       "00000001-0000-7000-8000-000000000001",
			Name:     "Endeavour",
			Registry: "BSV-1701",
		},
		DepartsAt:    timestamppb.New(departs),
		ReturnsAt:    timestamppb.New(returns),
		DepartsAtGsd: gsd.Format(departs),
		ReturnsAtGsd: gsd.Format(returns),
		Status:       catalogv1.VoyageStatus_VOYAGE_STATUS_SCHEDULED,
	}
}
