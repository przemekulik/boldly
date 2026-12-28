// Integration tests for GetVoyage, against a test database.

package catalog

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

func TestGetVoyage(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)

	// The whole expected message for the seed's delayed voyage, built from the seed's values.
	departs, departsGSD := ts(day(t, 45, "09:00"))
	returns, returnsGSD := ts(day(t, 50, "18:00"))
	arr1, arr1GSD := ts(day(t, 46, "08:00"))
	dep1, dep1GSD := ts(day(t, 46, "18:00"))
	arr2, arr2GSD := ts(day(t, 48, "08:00"))
	dep2, dep2GSD := ts(day(t, 48, "20:00"))
	clanlandsStart, clanlandsStartGSD := ts(day(t, 46, "09:00"))
	clanlandsEnd, clanlandsEndGSD := ts(day(t, 46, "17:00"))
	monasteryStart, monasteryStartGSD := ts(day(t, 48, "09:00"))
	monasteryEnd, monasteryEndGSD := ts(day(t, 48, "13:00"))
	seravi := &catalogv1.Voyage{
		Id:          "00000003-0000-7000-8000-000000000004",
		Name:        "Seravi Moonrise Pilgrimage",
		Description: "A quiet voyage in five days. Watch the moon Ishara rise over Antares IV, the hour when the Seravi begin to sing, then travel on to the monasteries where the songs come from.",
		Starship: &catalogv1.Starship{
			Id: "00000001-0000-7000-8000-000000000003", Name: "Intrepid", Registry: "BSV-7465",
			Description: "Small, quick and friendly. Intrepid sails our short voyages, and by the second day the crew knows every guest by name.",
			// Intrepid has no Flag Suite; the list keeps the ship's order.
			CabinClasses: []*catalogv1.CabinClass{
				{Id: "00000004-0000-7000-8000-000000000007", Name: "Berth", GuestsPerCabin: 4, CabinCount: 20,
					Description: "Four bunks in a snug cabin close to the galley. You will spend little time in it, and you will always know when breakfast is ready."},
				{Id: "00000004-0000-7000-8000-000000000008", Name: "Stateroom", GuestsPerCabin: 2, CabinCount: 8,
					Description: "A small cabin for two with a real door, a real bed and a window. On a ship this size, that is luxury."},
			},
		},
		DepartsAt: departs, DepartsAtGsd: departsGSD,
		ReturnsAt: returns, ReturnsAtGsd: returnsGSD,
		Status: catalogv1.VoyageStatus_VOYAGE_STATUS_DELAYED,
		Itinerary: []*catalogv1.PortCall{
			{
				Destination: &catalogv1.Destination{
					Id: "00000002-0000-7000-8000-000000000003", Name: "Antares IV", Kind: catalogv1.DestinationKind_DESTINATION_KIND_PLANET,
					Gravity: 1.4, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_DENSE_OXYGEN,
					Description: "The home of the Kharrak: deep green valleys, one for each clan. The air is dense and you will feel heavier here, so walk slowly. Your hosts will feed you before they ask your name.",
				},
				ArrivesAt: arr1, ArrivesAtGsd: arr1GSD, DepartsAt: dep1, DepartsAtGsd: dep1GSD,
				Treks: []*catalogv1.Trek{{
					Id: "00000006-0000-7000-8000-000000000008", Name: "Kharrak clanlands trek",
					Description: "A full day in the valley of a Kharrak clan: a slow walk, a very long lunch and family songs you will be asked to join. Strong gravity, so take it easy.",
					StartsAt:    clanlandsStart, StartsAtGsd: clanlandsStartGSD, EndsAt: clanlandsEnd, EndsAtGsd: clanlandsEndGSD,
				}},
			},
			{
				Destination: &catalogv1.Destination{
					Id: "00000002-0000-7000-8000-000000000004", Name: "Ishara", Kind: catalogv1.DestinationKind_DESTINATION_KIND_MOON,
					Gravity: 0.3, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_THIN_OXYGEN,
					Description: "The small moon of Antares IV, where the Seravi built their monasteries. Weak gravity makes every step long and slow, and the thin air carries almost no sound.",
				},
				ArrivesAt: arr2, ArrivesAtGsd: arr2GSD, DepartsAt: dep2, DepartsAtGsd: dep2GSD,
				Treks: []*catalogv1.Trek{{
					Id: "00000006-0000-7000-8000-000000000009", Name: "Seravi monastery trek",
					Description: "A morning in a Seravi monastery, spent in silence. The monks show you their hand-drawn star charts without a word, and most guests find they don't miss talking.",
					StartsAt:    monasteryStart, StartsAtGsd: monasteryStartGSD, EndsAt: monasteryEnd, EndsAtGsd: monasteryEndGSD,
				}},
			},
		},
	}

	tests := []struct {
		name     string
		id       string
		want     *catalogv1.Voyage // checked when wantCode is 0
		wantCode connect.Code      // 0 means success
	}{
		{name: "existing voyage is returned in full", id: seravi.GetId(), want: seravi},
		{name: "unknown id gives not_found", id: "00000003-0000-7000-8000-000000000099", wantCode: connect.CodeNotFound},
		{name: "malformed id gives invalid_argument", id: "abc", wantCode: connect.CodeInvalidArgument},
		{name: "empty id gives invalid_argument", id: "", wantCode: connect.CodeInvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := svc.GetVoyage(t.Context(), connect.NewRequest(&catalogv1.GetVoyageRequest{Id: tt.id}))
			if tt.wantCode != 0 {
				if connect.CodeOf(err) != tt.wantCode {
					t.Fatalf("got error %v, want code %v", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			// protocmp.Transform teaches cmp how to compare protobuf messages.
			if diff := cmp.Diff(tt.want, res.Msg.GetVoyage(), protocmp.Transform()); diff != "" {
				t.Errorf("voyage (-want +got):\n%s", diff)
			}
		})
	}
}

// Each stop shows its own treks: none at Starbase Polaris, two at Tau Ceti Outpost with the sooner one first.
func TestGetVoyageListsTreksPerPortCall(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	res, err := svc.GetVoyage(t.Context(),
		connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000002"}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{} // destination → its treks' names
	for _, p := range res.Msg.GetVoyage().GetItinerary() {
		names := []string{}
		for _, trek := range p.GetTreks() {
			names = append(names, trek.GetName())
		}
		got[p.GetDestination().GetName()] = names
	}
	want := map[string][]string{
		"Starbase Polaris": {},
		"Tau Ceti Outpost": {"Outpost observatory trek", "Frontier spacewalk"},
		"Vega Prime":       {"Ostrani bazaar trek"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("treks (-want +got):\n%s", diff)
	}
}

// Edge cases the seed doesn't cover.

func TestVoyageWithoutPortCalls(t *testing.T) {
	svc, pool := newService(t, testdb.Empty)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO starship (id, name, registry, description)
		VALUES ('00000001-0000-7000-8000-0000000000aa', 'Test Ship', 'BSV-0001', '{"en": "For tests"}');
		INSERT INTO voyage (id, name, description, starship_id, departs_at, returns_at)
		VALUES ('00000003-0000-7000-8000-0000000000aa', '{"en": "Nonstop"}', '{"en": "For tests"}',
			'00000001-0000-7000-8000-0000000000aa', now(), now() + interval '1 day');`)
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.GetVoyage(ctx, connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-0000000000aa"}))
	if err != nil {
		t.Fatal(err)
	}
	v := res.Msg.GetVoyage()
	if len(v.GetItinerary()) != 0 {
		t.Errorf("got %d port calls, want none", len(v.GetItinerary()))
	}
	// Status was left to the column default ('scheduled').
	if v.GetStatus() != catalogv1.VoyageStatus_VOYAGE_STATUS_SCHEDULED {
		t.Errorf("status = %v, want SCHEDULED", v.GetStatus())
	}
}
