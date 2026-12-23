// Integration tests for GetVoyageAvailability, against a test database.

package inventory

import (
	"log/slog"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// The Tau Ceti Frontier Expedition, on Endeavour (Berth 30, Stateroom 16, Flag Suite 2).
const tauCeti = "00000003-0000-7000-8000-000000000002"

func TestGetVoyageAvailability(t *testing.T) {
	tests := []struct {
		name  string
		setup string // SQL run before the call; "" for the seed as it is
		want  []*inventoryv1.CabinAvailability
	}{
		{
			name: "seed gives every cabin free, in the ship's order",
			want: []*inventoryv1.CabinAvailability{
				{CabinClassId: "00000004-0000-7000-8000-000000000001", CabinsLeft: 30},
				{CabinClassId: "00000004-0000-7000-8000-000000000002", CabinsLeft: 16},
				{CabinClassId: "00000004-0000-7000-8000-000000000003", CabinsLeft: 2},
			},
		},
		{
			name: "held and booked cabins are not left",
			setup: `UPDATE cabin_inventory SET held = 3, booked = 5
				WHERE voyage_id = '` + tauCeti + `' AND cabin_class_id = '00000004-0000-7000-8000-000000000001'`,
			want: []*inventoryv1.CabinAvailability{
				{CabinClassId: "00000004-0000-7000-8000-000000000001", CabinsLeft: 22},
				{CabinClassId: "00000004-0000-7000-8000-000000000002", CabinsLeft: 16},
				{CabinClassId: "00000004-0000-7000-8000-000000000003", CabinsLeft: 2},
			},
		},
		{
			name:  "ship without cabin classes gives an empty list, not an error",
			setup: `DELETE FROM cabin_inventory WHERE voyage_id = '` + tauCeti + `'`,
			want:  []*inventoryv1.CabinAvailability{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			if tt.setup != "" {
				if _, err := pool.Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}
			svc := NewService(pool, 15*time.Minute, slog.New(slog.DiscardHandler))

			res, err := svc.GetVoyageAvailability(t.Context(),
				connect.NewRequest(&inventoryv1.GetVoyageAvailabilityRequest{VoyageId: tauCeti}))
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, res.Msg.GetCabinClasses(), protocmp.Transform()); diff != "" {
				t.Errorf("availability (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGetVoyageAvailabilityOfTreks(t *testing.T) {
	const (
		observatory = "00000006-0000-7000-8000-000000000003"
		bazaar      = "00000006-0000-7000-8000-000000000004"
	)
	tests := []struct {
		name  string
		setup string // SQL run before the call; "" for the seed as it is
		want  []*inventoryv1.TrekAvailability
	}{
		{
			name: "seed gives every place free, soonest trek first",
			want: []*inventoryv1.TrekAvailability{
				{TrekId: observatory, PlacesLeft: 12}, {TrekId: spacewalk, PlacesLeft: 4}, {TrekId: bazaar, PlacesLeft: 20},
			},
		},
		{
			name:  "held and booked places are not left",
			setup: "UPDATE trek_inventory SET held = 1, booked = 3 WHERE trek_id = '" + spacewalk + "'",
			want: []*inventoryv1.TrekAvailability{
				{TrekId: observatory, PlacesLeft: 12}, {TrekId: spacewalk, PlacesLeft: 0}, {TrekId: bazaar, PlacesLeft: 20},
			},
		},
		{
			name:  "voyage without treks gives an empty list",
			setup: "DELETE FROM trek",
			want:  []*inventoryv1.TrekAvailability{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			if tt.setup != "" { // as the owner: the engine may not delete treks
				if _, err := testdb.Owner(t, pool).Exec(t.Context(), tt.setup); err != nil {
					t.Fatal(err)
				}
			}
			svc := NewService(pool, 15*time.Minute, slog.New(slog.DiscardHandler))

			res, err := svc.GetVoyageAvailability(t.Context(),
				connect.NewRequest(&inventoryv1.GetVoyageAvailabilityRequest{VoyageId: tauCeti}))
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, res.Msg.GetTreks(), protocmp.Transform()); diff != "" {
				t.Errorf("treks (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGetVoyageAvailabilityErrors(t *testing.T) {
	tests := []struct {
		name     string
		voyageID string
		wantCode connect.Code
	}{
		{name: "unknown voyage gives not found", voyageID: "00000003-0000-7000-8000-000000000099", wantCode: connect.CodeNotFound},
		{name: "id that isn't a UUID gives invalid argument", voyageID: "abc", wantCode: connect.CodeInvalidArgument},
	}
	svc := NewService(testdb.New(t, testdb.Seeded), 15*time.Minute, slog.New(slog.DiscardHandler))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.GetVoyageAvailability(t.Context(),
				connect.NewRequest(&inventoryv1.GetVoyageAvailabilityRequest{VoyageId: tt.voyageID}))
			if got := connect.CodeOf(err); got != tt.wantCode {
				t.Errorf("got %v (%v), want %v", got, err, tt.wantCode)
			}
		})
	}
}
