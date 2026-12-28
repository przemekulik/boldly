// Tests for the peak-season scenario pack (engine/seeds/peak-season.sql): that it loads, sells what it says, and gives
// data the engine could have made itself.

package booking

import (
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

func TestPeakSeasonLeavesTheseCabinsAndPlaces(t *testing.T) {
	pool := testdb.WithPack(t, "peak-season")

	rows, err := pool.Query(t.Context(), `
		SELECT (v.name->>'en') || ': ' || (c.name->>'en'), i.capacity - i.held - i.booked FROM cabin_inventory i
		JOIN voyage v ON v.id = i.voyage_id JOIN cabin_class c ON c.id = i.cabin_class_id
		UNION ALL
		SELECT (v.name->>'en') || ': ' || (tt.name->>'en'), i.capacity - i.held - i.booked FROM trek_inventory i
		JOIN trek t ON t.id = i.trek_id JOIN voyage v ON v.id = t.voyage_id
		JOIN trek_type tt ON tt.id = t.trek_type_id`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	var name string
	var left int
	// ForEachRow scans each row into the variables, then runs the function.
	_, err = pgx.ForEachRow(rows, []any{&name, &left}, func() error { got[name] = left; return nil })
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]int{
		"Ostrani Bazaar Weekender: Berth":               0,
		"Ostrani Bazaar Weekender: Stateroom":           0,
		"Ostrani Bazaar Weekender: Ostrani bazaar trek": 2,

		"Tau Ceti Frontier Expedition: Berth":                    3,
		"Tau Ceti Frontier Expedition: Stateroom":                1,
		"Tau Ceti Frontier Expedition: Flag Suite":               1,
		"Tau Ceti Frontier Expedition: Frontier spacewalk":       1,
		"Tau Ceti Frontier Expedition: Outpost observatory trek": 2,
		"Tau Ceti Frontier Expedition: Ostrani bazaar trek":      6,

		"Antares Grand Tour: Kharrak Clanlands: Berth":                  12,
		"Antares Grand Tour: Kharrak Clanlands: Stateroom":              5,
		"Antares Grand Tour: Kharrak Clanlands: Flag Suite":             0,
		"Antares Grand Tour: Kharrak Clanlands: Kharrak clanlands trek": 0,
		"Antares Grand Tour: Kharrak Clanlands: Seravi monastery trek":  2,
		"Antares Grand Tour: Kharrak Clanlands: Ostrani bazaar trek":    8,

		"Seravi Moonrise Pilgrimage: Berth":                  16,
		"Seravi Moonrise Pilgrimage: Stateroom":              6,
		"Seravi Moonrise Pilgrimage: Kharrak clanlands trek": 14,
		"Seravi Moonrise Pilgrimage: Seravi monastery trek":  6,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("left (-want +got):\n%s", diff)
	}
}

// Each query counts rows that break a rule the engine keeps but the tables can't check, so 0 is right.
func TestPeakSeasonBookingsKeepTheEnginesRules(t *testing.T) {
	pool := testdb.Owner(t, testdb.WithPack(t, "peak-season")) // the owner may also read audit records and events
	tests := []struct{ name, query string }{
		{"every cabin counter is the sum of its bookings", `SELECT count(*) FROM cabin_inventory i WHERE booked <>
			(SELECT coalesce(sum(bc.cabins), 0) FROM booking_cabin bc JOIN booking b ON b.id = bc.booking_id
			 WHERE b.voyage_id = i.voyage_id AND bc.cabin_class_id = i.cabin_class_id)`},
		{"every trek counter is the sum of its bookings", `SELECT count(*) FROM trek_inventory i WHERE booked <>
			(SELECT coalesce(sum(bt.places), 0) FROM booking_trek bt WHERE bt.trek_id = i.trek_id)`},
		{"every booking has a cabin", `SELECT count(*) FROM booking b
			WHERE NOT EXISTS (SELECT FROM booking_cabin bc WHERE bc.booking_id = b.id)`},
		{"every booking has travellers, and room for them", `SELECT count(*) FROM booking b WHERE
			(SELECT count(*) FROM traveller t WHERE t.booking_id = b.id) NOT BETWEEN 1 AND
			(SELECT sum(bc.cabins * c.guests_per_cabin) FROM booking_cabin bc
			 JOIN cabin_class c ON c.id = bc.cabin_class_id WHERE bc.booking_id = b.id)`},
		{"no booking has more places on a trek than travellers", `SELECT count(*) FROM booking_trek bt WHERE places >
			(SELECT count(*) FROM traveller t WHERE t.booking_id = bt.booking_id)`},
		{"every trek is on its booking's voyage", `SELECT count(*) FROM booking_trek bt
			JOIN booking b ON b.id = bt.booking_id JOIN trek t ON t.id = bt.trek_id WHERE t.voyage_id <> b.voyage_id`},
		{"every hold is confirmed", "SELECT count(*) FROM hold WHERE status <> 'confirmed'"},
		{"every sale is in the past", `SELECT count(*) FROM booking
			WHERE confirmed_at >= (SELECT min(departs_at) - interval '3 days' FROM voyage)`},
		{"nothing is audited or published", // ADR 0014 rule 4
			"SELECT (SELECT count(*) FROM audit_record) + (SELECT count(*) FROM outbox)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var broken int
			if err := pool.QueryRow(t.Context(), tt.query).Scan(&broken); err != nil {
				t.Fatal(err)
			}
			if broken != 0 {
				t.Errorf("got %d that break the rule, want 0", broken)
			}
		})
	}
}

// Elena's booking is the one a demo uses. She paid the prices of before the season; the suite costs more now.
func TestPeakSeasonElenaCanLookUpAndCancelHerBooking(t *testing.T) {
	pool := testdb.WithPack(t, "peak-season")
	svc := NewService(pool, slog.New(slog.DiscardHandler))

	booked, err := get(t, svc, elena, "BLD-7Q4K2")
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(booked.GetTotal(), euros(8100)) || len(booked.GetTravellers()) != 2 {
		t.Errorf("got %v, want a total of €8,100 and 2 travellers", booked)
	}
	var suiteNow int64
	err = pool.QueryRow(t.Context(),
		"SELECT amount FROM fare WHERE voyage_id = $1 AND cabin_class_id = $2 AND currency = 'EUR'", tauCeti, flagSuite).
		Scan(&suiteNow)
	if err != nil || suiteNow != 9380_00 {
		t.Errorf("got the suite at %d, %v; want €9,380 now", suiteNow, err)
	}

	cancelled, err := cancel(t, svc, elena, "BLD-7Q4K2")
	if err != nil || cancelled.GetStatus() != bookingv1.BookingStatus_BOOKING_STATUS_CANCELLED {
		t.Fatalf("got %v, %v; want it cancelled", cancelled, err)
	}
	var left int
	err = pool.QueryRow(t.Context(), `SELECT capacity - held - booked FROM cabin_inventory
		WHERE voyage_id = $1 AND cabin_class_id = $2`, tauCeti, flagSuite).Scan(&left)
	if err != nil || left != 2 {
		t.Errorf("got %d suites left, %v; want 2: hers is free again", left, err)
	}
}
