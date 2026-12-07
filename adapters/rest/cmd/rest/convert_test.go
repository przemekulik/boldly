// Unit tests for turning the engine's answers into REST shapes (convert.go). No engine needed.

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// Made-up ids and times, only for these tests.
const (
	voyageID      = "00000003-0000-7000-8000-000000000004"
	starshipID    = "00000001-0000-7000-8000-000000000001"
	destinationID = "00000002-0000-7000-8000-000000000001"
)

var (
	departs = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	returns = time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)
)

// engineVoyage is one voyage as the engine sends it, with one port call.
func engineVoyage() *catalogv1.Voyage {
	return &catalogv1.Voyage{
		Id:           voyageID,
		Name:         "Nebula Rim Expedition",
		Starship:     &catalogv1.Starship{Id: starshipID, Name: "Endeavour", Registry: "BSV-1701"},
		DepartsAt:    timestamppb.New(departs),
		DepartsAtGsd: "3026.967",
		ReturnsAt:    timestamppb.New(returns),
		ReturnsAtGsd: "3027.006",
		Status:       catalogv1.VoyageStatus_VOYAGE_STATUS_DELAYED,
		Itinerary: []*catalogv1.PortCall{{
			Destination: &catalogv1.Destination{
				Id: destinationID, Name: "Starbase Polaris", Kind: catalogv1.DestinationKind_DESTINATION_KIND_STATION,
			},
			ArrivesAt: timestamppb.New(departs.Add(48 * time.Hour)), ArrivesAtGsd: "3026.972",
			DepartsAt: timestamppb.New(departs.Add(60 * time.Hour)), DepartsAtGsd: "3026.974",
		}},
	}
}

// Every field is carried over; times become Go times, and status and kind become plain words.
func TestToVoyage(t *testing.T) {
	want := api.Voyage{
		Id:           uuid.MustParse(voyageID),
		Name:         "Nebula Rim Expedition",
		Starship:     api.Starship{Id: uuid.MustParse(starshipID), Name: "Endeavour", Registry: "BSV-1701"},
		DepartsAt:    departs,
		DepartsAtGsd: "3026.967",
		ReturnsAt:    returns,
		ReturnsAtGsd: "3027.006",
		Status:       api.Delayed,
		Itinerary: []api.PortCall{{
			Destination: api.Destination{Id: uuid.MustParse(destinationID), Name: "Starbase Polaris", Kind: api.Station},
			ArrivesAt:   departs.Add(48 * time.Hour), ArrivesAtGsd: "3026.972",
			DepartsAt: departs.Add(60 * time.Hour), DepartsAtGsd: "3026.974",
		}},
	}

	got, err := toVoyage(engineVoyage())

	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("voyage (-want +got):\n%s", diff)
	}
}

// Something the REST API can't show is an error (our fault, so the client will get 500), never a wrong answer.
func TestToVoyageRefusesWhatRESTCantShow(t *testing.T) {
	tests := []struct {
		name    string
		change  func(v *catalogv1.Voyage) // spoils one field of a good voyage
		wantErr string                    // text the error must contain
	}{
		{name: "voyage id that isn't a UUID", wantErr: `voyage id "abc"`,
			change: func(v *catalogv1.Voyage) { v.Id = "abc" }},
		{name: "unspecified status", wantErr: "VOYAGE_STATUS_UNSPECIFIED",
			change: func(v *catalogv1.Voyage) { v.Status = catalogv1.VoyageStatus_VOYAGE_STATUS_UNSPECIFIED }},
		{name: "unspecified destination kind", wantErr: "DESTINATION_KIND_UNSPECIFIED",
			change: func(v *catalogv1.Voyage) {
				v.Itinerary[0].Destination.Kind = catalogv1.DestinationKind_DESTINATION_KIND_UNSPECIFIED
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := engineVoyage()
			tt.change(v)

			_, err := toVoyage(v)

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("got error %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}
