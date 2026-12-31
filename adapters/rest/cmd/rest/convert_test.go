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
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// Made-up ids and times, only for these tests.
const (
	voyageID      = "00000003-0000-7000-8000-000000000004"
	starshipID    = "00000001-0000-7000-8000-000000000001"
	destinationID = "00000002-0000-7000-8000-000000000001"
	cabinClassID  = "00000004-0000-7000-8000-000000000001"
	trekID        = "00000006-0000-7000-8000-000000000001"
	startID       = "00000002-0000-7000-8000-000000000006"
	endID         = "00000002-0000-7000-8000-000000000007"
)

var (
	departs = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	returns = time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)
)

// engineVoyage is one voyage as the engine sends it, with one port call and one trek there.
func engineVoyage() *catalogv1.Voyage {
	return &catalogv1.Voyage{
		Id:          voyageID,
		Name:        "Nebula Rim Expedition",
		Description: "Along the rim.",
		Starship: &catalogv1.Starship{
			Id: starshipID, Name: "Endeavour", Description: "A ship.", Registry: "BSV-1701",
			CabinClasses: []*catalogv1.CabinClass{{Id: cabinClassID, Name: "Berth", Description: "Four bunks.", GuestsPerCabin: 4, CabinCount: 30}},
		},
		DepartsAt:    timestamppb.New(departs),
		DepartsAtGsd: "3026.967",
		DepartsFrom: &catalogv1.Destination{
			Id: startID, Name: "Luna Dock", Description: "A dock.", Kind: catalogv1.DestinationKind_DESTINATION_KIND_STATION,
			Gravity: 0.17, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_OXYGEN,
		},
		ReturnsAt:    timestamppb.New(returns),
		ReturnsAtGsd: "3027.006",
		ReturnsTo: &catalogv1.Destination{
			Id: endID, Name: "Far Moon", Description: "A moon.", Kind: catalogv1.DestinationKind_DESTINATION_KIND_MOON,
			Gravity: 0.2, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_THIN_OXYGEN,
		},
		Status: catalogv1.VoyageStatus_VOYAGE_STATUS_DELAYED,
		Itinerary: []*catalogv1.PortCall{{
			Destination: &catalogv1.Destination{
				Id: destinationID, Name: "Starbase Polaris", Description: "A station.", Kind: catalogv1.DestinationKind_DESTINATION_KIND_STATION,
				Gravity: 0.3, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_THIN_OXYGEN,
			},
			ArrivesAt: timestamppb.New(departs.Add(48 * time.Hour)), ArrivesAtGsd: "3026.972",
			DepartsAt: timestamppb.New(departs.Add(60 * time.Hour)), DepartsAtGsd: "3026.974",
			Treks: []*catalogv1.Trek{{
				Id: trekID, Name: "Hull walk trek", Description: "A walk outside.",
				StartsAt: timestamppb.New(departs.Add(50 * time.Hour)), StartsAtGsd: "3026.973",
				EndsAt: timestamppb.New(departs.Add(52 * time.Hour)), EndsAtGsd: "3026.973",
			}},
		}},
	}
}

// Every field is carried over; times become Go times, and status and kind become plain words.
func TestToVoyage(t *testing.T) {
	want := api.Voyage{
		Id:          uuid.MustParse(voyageID),
		Name:        "Nebula Rim Expedition",
		Description: "Along the rim.",
		Starship: api.Starship{
			Id: uuid.MustParse(starshipID), Name: "Endeavour", Description: "A ship.", Registry: "BSV-1701",
			CabinClasses: []api.CabinClass{{Id: uuid.MustParse(cabinClassID), Name: "Berth", Description: "Four bunks.", GuestsPerCabin: 4, CabinCount: 30}},
		},
		DepartsAt:    departs,
		DepartsAtGsd: "3026.967",
		DepartsFrom: api.Destination{Id: uuid.MustParse(startID), Name: "Luna Dock", Description: "A dock.", Kind: api.Station,
			Gravity: 0.17, Atmosphere: api.Oxygen},
		ReturnsAt:    returns,
		ReturnsAtGsd: "3027.006",
		ReturnsTo: api.Destination{Id: uuid.MustParse(endID), Name: "Far Moon", Description: "A moon.", Kind: api.Moon,
			Gravity: 0.2, Atmosphere: api.ThinOxygen},
		Status: api.VoyageStatusDelayed,
		Itinerary: []api.PortCall{{
			Destination: api.Destination{Id: uuid.MustParse(destinationID), Name: "Starbase Polaris", Description: "A station.", Kind: api.Station,
				Gravity: 0.3, Atmosphere: api.ThinOxygen},
			ArrivesAt: departs.Add(48 * time.Hour), ArrivesAtGsd: "3026.972",
			DepartsAt: departs.Add(60 * time.Hour), DepartsAtGsd: "3026.974",
			Treks: []api.Trek{{
				Id: uuid.MustParse(trekID), Name: "Hull walk trek", Description: "A walk outside.",
				StartsAt: departs.Add(50 * time.Hour), StartsAtGsd: "3026.973",
				EndsAt: departs.Add(52 * time.Hour), EndsAtGsd: "3026.973",
			}},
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
		{name: "cabin class id that isn't a UUID", wantErr: `cabin class id "abc"`,
			change: func(v *catalogv1.Voyage) { v.Starship.CabinClasses[0].Id = "abc" }},
		{name: "trek id that isn't a UUID", wantErr: `trek id "abc"`,
			change: func(v *catalogv1.Voyage) { v.Itinerary[0].Treks[0].Id = "abc" }},
		{name: "unspecified status", wantErr: "VOYAGE_STATUS_UNSPECIFIED",
			change: func(v *catalogv1.Voyage) { v.Status = catalogv1.VoyageStatus_VOYAGE_STATUS_UNSPECIFIED }},
		{name: "unspecified destination kind", wantErr: "DESTINATION_KIND_UNSPECIFIED",
			change: func(v *catalogv1.Voyage) {
				v.Itinerary[0].Destination.Kind = catalogv1.DestinationKind_DESTINATION_KIND_UNSPECIFIED
			}},
		{name: "no place of departure", wantErr: "where voyage " + voyageID + " departs from",
			change: func(v *catalogv1.Voyage) { v.DepartsFrom = nil }},
		{name: "no place of return", wantErr: "where voyage " + voyageID + " returns to",
			change: func(v *catalogv1.Voyage) { v.ReturnsTo = nil }},
		{name: "unspecified atmosphere", wantErr: "ATMOSPHERE_UNSPECIFIED",
			change: func(v *catalogv1.Voyage) {
				v.Itinerary[0].Destination.Atmosphere = catalogv1.Atmosphere_ATMOSPHERE_UNSPECIFIED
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

// Cabins and trek places left are carried over by ID, in the engine's order.
func TestToAvailability(t *testing.T) {
	got, err := toAvailability(&inventoryv1.GetVoyageAvailabilityResponse{
		CabinClasses: []*inventoryv1.CabinAvailability{{CabinClassId: cabinClassID, CabinsLeft: 22}},
		Treks:        []*inventoryv1.TrekAvailability{{TrekId: trekID, PlacesLeft: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := api.VoyageAvailability{
		CabinClasses: []api.CabinAvailability{{CabinClassId: uuid.MustParse(cabinClassID), CabinsLeft: 22}},
		Treks:        []api.TrekAvailability{{TrekId: uuid.MustParse(trekID), PlacesLeft: 4}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("availability (-want +got):\n%s", diff)
	}
}

// A cabin class ID that isn't a UUID is an error (our fault, so the client will get 500), never a wrong answer.
func TestToAvailabilityRefusesIDThatIsNotAUUID(t *testing.T) {
	_, err := toAvailability(&inventoryv1.GetVoyageAvailabilityResponse{
		CabinClasses: []*inventoryv1.CabinAvailability{{CabinClassId: "abc", CabinsLeft: 1}},
	})
	if err == nil || !strings.Contains(err.Error(), `cabin class id "abc"`) {
		t.Errorf("got error %v, want one naming the cabin class id", err)
	}
}
