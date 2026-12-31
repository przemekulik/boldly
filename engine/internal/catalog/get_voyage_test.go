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
	dep1, dep1GSD := ts(day(t, 46, "23:00"))
	arr2, arr2GSD := ts(day(t, 48, "08:00"))
	dep2, dep2GSD := ts(day(t, 48, "20:00"))
	clanlandsStart, clanlandsStartGSD := ts(day(t, 46, "09:00"))
	clanlandsEnd, clanlandsEndGSD := ts(day(t, 46, "17:00"))
	monasteryStart, monasteryStartGSD := ts(day(t, 48, "09:00"))
	monasteryEnd, monasteryEndGSD := ts(day(t, 48, "13:00"))
	lunaDock := &catalogv1.Destination{
		Id: "00000002-0000-7000-8000-000000000006", Name: "Luna Dock", Kind: catalogv1.DestinationKind_DESTINATION_KIND_STATION,
		Gravity: 0.17, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_OXYGEN,
		Description: "Every voyage starts and ends here, on Earth's Moon. Shuttles from Earth arrive all day. From the great window in the departure hall you see the whole Earth, and in one sixth of its gravity even your luggage feels light.",
	}
	seravi := &catalogv1.Voyage{
		Id:          "00000003-0000-7000-8000-000000000004",
		Name:        "Seravi Moonrise Pilgrimage",
		Description: "A quiet voyage in five days. From Antares IV, watch the moon Ishara rise and tiny lights appear on it, one by one. Then travel to the moon itself, where the Seravi speak with light.",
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
		DepartsAt: departs, DepartsAtGsd: departsGSD, DepartsFrom: lunaDock,
		ReturnsAt: returns, ReturnsAtGsd: returnsGSD, ReturnsTo: lunaDock,
		Status: catalogv1.VoyageStatus_VOYAGE_STATUS_DELAYED,
		Itinerary: []*catalogv1.PortCall{
			{
				Destination: &catalogv1.Destination{
					Id: "00000002-0000-7000-8000-000000000003", Name: "Antares IV", Kind: catalogv1.DestinationKind_DESTINATION_KIND_PLANET,
					Gravity: 1.4, Atmosphere: catalogv1.Atmosphere_ATMOSPHERE_DENSE_OXYGEN,
					Description: "The home of the Kharrak: long green valleys in the mist under a large red sun, one for each clan, with an old stone hall at its heart. The air is dense and you will feel heavier, so walk slowly. Your hosts will feed you before they ask your name.",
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
					Description: "The small moon of Antares IV. Weak gravity makes every step long and slow, and the thin air carries almost no sound, so the Seravi speak with light, from tower to tower. When the green planet rises, all their monasteries light up.",
				},
				ArrivesAt: arr2, ArrivesAtGsd: arr2GSD, DepartsAt: dep2, DepartsAtGsd: dep2GSD,
				Treks: []*catalogv1.Trek{{
					Id: "00000006-0000-7000-8000-000000000009", Name: "Seravi monastery trek",
					Description: "A morning in a Seravi monastery, spent in silence. The monks show you their hand-drawn star charts without a word. When Antares IV rises, the towers light up one after another, and you light a lamp of your own.",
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

// Each stop shows its own treks: none at Starbase Polaris, two at Cygnus X-1 Station with the sooner one first.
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
		"Starbase Polaris":   {},
		"Cygnus X-1 Station": {"Observatory trek", "Frontier spacewalk"},
		"Vega Prime":         {"Ostrani bazaar trek"},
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
		INSERT INTO destination (id, name, kind, gravity, atmosphere, description)
		VALUES ('00000002-0000-7000-8000-0000000000aa', 'Test Start', 'station', 1, 'oxygen', '{"en": "For tests"}'),
			('00000002-0000-7000-8000-0000000000bb', 'Test End', 'station', 1, 'oxygen', '{"en": "For tests"}');
		INSERT INTO voyage (id, name, description, starship_id, departs_at, returns_at, departs_from_id, returns_to_id)
		VALUES ('00000003-0000-7000-8000-0000000000aa', '{"en": "Nonstop"}', '{"en": "For tests"}',
			'00000001-0000-7000-8000-0000000000aa', now(), now() + interval '1 day',
			'00000002-0000-7000-8000-0000000000aa', '00000002-0000-7000-8000-0000000000bb');`)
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
	// It may end somewhere else than it starts; every voyage of the seed ends where it starts.
	if from, to := v.GetDepartsFrom().GetName(), v.GetReturnsTo().GetName(); from != "Test Start" || to != "Test End" {
		t.Errorf("got a voyage from %q to %q, want from Test Start to Test End", from, to)
	}
	// Status was left to the column default ('scheduled').
	if v.GetStatus() != catalogv1.VoyageStatus_VOYAGE_STATUS_SCHEDULED {
		t.Errorf("status = %v, want SCHEDULED", v.GetStatus())
	}
}
