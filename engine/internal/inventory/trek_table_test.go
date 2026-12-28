// Integration tests for the trek tables (migrations 00008, 00009 and 00017): the rules Postgres itself keeps, what the
// engine may do with them, and how the seed fills them.

package inventory

import (
	"testing"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// Seed IDs of treks: two on the Tau Ceti voyage, and one of another voyage.
const (
	spacewalk   = "00000006-0000-7000-8000-000000000002" // Frontier spacewalk: 4 places
	observatory = "00000006-0000-7000-8000-000000000003" // Outpost observatory trek: 12 places
	weekendTrek = "00000006-0000-7000-8000-000000000001" // Ostrani Bazaar Weekender's trek
)

// Seed IDs of trek types.
const (
	bazaarType    = "0000000a-0000-7000-8000-000000000001" // Ostrani bazaar trek
	spacewalkType = "0000000a-0000-7000-8000-000000000002" // Frontier spacewalk
)

func TestSeedTreksFitTheirPortCallsAndAreAllFree(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)

	// Each query counts rows that break the rule; all must be 0.
	checks := []struct {
		name  string
		query string
	}{
		{
			name: "a trek takes place while the ship isn't in port",
			query: `SELECT count(*) FROM trek t
				JOIN port_call p ON p.voyage_id = t.voyage_id AND p.seq = t.port_call_seq
				WHERE t.starts_at < p.arrives_at OR t.ends_at > p.departs_at`,
		},
		{
			name: "a trek's type belongs to another destination than its port call",
			query: `SELECT count(*) FROM trek t
				JOIN port_call p ON p.voyage_id = t.voyage_id AND p.seq = t.port_call_seq
				JOIN trek_type tt ON tt.id = t.trek_type_id
				WHERE tt.destination_id <> p.destination_id`,
		},
		{
			name: "a trek has no places, or some are taken",
			query: `SELECT count(*) FROM trek t LEFT JOIN trek_inventory i ON i.trek_id = t.id
				WHERE i.trek_id IS NULL OR i.capacity = 0 OR i.held <> 0 OR i.booked <> 0`,
		},
	}
	for _, c := range checks {
		var broken int
		if err := pool.QueryRow(t.Context(), c.query).Scan(&broken); err != nil {
			t.Fatal(err)
		}
		if broken != 0 {
			t.Errorf("%s: %d rows", c.name, broken)
		}
	}

	// The demo story: several treks at Tau Ceti Outpost, none at Starbase Polaris.
	var outpost, polaris int
	err := pool.QueryRow(t.Context(), `SELECT
		count(*) FILTER (WHERE d.name = 'Tau Ceti Outpost'), count(*) FILTER (WHERE d.name = 'Starbase Polaris')
		FROM trek t
		JOIN port_call p ON p.voyage_id = t.voyage_id AND p.seq = t.port_call_seq
		JOIN destination d ON d.id = p.destination_id`).Scan(&outpost, &polaris)
	if err != nil {
		t.Fatal(err)
	}
	if outpost != 2 || polaris != 0 {
		t.Errorf("got %d treks at Tau Ceti Outpost and %d at Starbase Polaris, want 2 and 0", outpost, polaris)
	}
}

// Each case adds one trek to the Tau Ceti voyage, as the owner, because the engine may not add treks.
func TestAddingTrek(t *testing.T) {
	tests := []struct {
		name     string
		values   string // for port_call_seq, trek_type_id, starts_at, ends_at
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "another trek at the same stop is accepted",
			values: "2, '" + bazaarType + "', now(), now() + interval '1 hour'"},
		{name: "same type at another stop is accepted",
			values: "1, '" + spacewalkType + "', now(), now() + interval '1 hour'"},
		{name: "same type at the same stop is refused", wantCode: "23505", // unique_violation
			values: "2, '" + spacewalkType + "', now(), now() + interval '1 hour'"},
		{name: "stop the voyage doesn't have is refused", wantCode: "23503", // foreign_key_violation
			values: "9, '" + bazaarType + "', now(), now() + interval '1 hour'"},
		{name: "unknown trek type is refused", wantCode: "23503",
			values: "2, '0000000a-0000-7000-8000-0000000000ff', now(), now() + interval '1 hour'"},
		{name: "end before the start is refused", wantCode: "23514", // check_violation
			values: "2, '" + bazaarType + "', now(), now() - interval '1 hour'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			_, err := testdb.Owner(t, pool).Exec(t.Context(),
				"INSERT INTO trek (voyage_id, port_call_seq, trek_type_id, starts_at, ends_at) VALUES ('"+tauCeti+"', "+tt.values+")")
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}

// What the engine's own user may do to the spacewalk's counters: sell its 4 places, and nothing else.
func TestEngineChangingTrekPlaces(t *testing.T) {
	tests := []struct {
		name     string
		change   string
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "last place is accepted", change: "UPDATE trek_inventory SET held = 1, booked = 3"},
		{name: "one more than the capacity is refused", wantCode: "23514",
			change: "UPDATE trek_inventory SET held = 2, booked = 3"},
		{name: "held below 0 is refused", change: "UPDATE trek_inventory SET held = -1", wantCode: "23514"},
		{name: "booked below 0 is refused", change: "UPDATE trek_inventory SET booked = -1", wantCode: "23514"},
		{name: "changing the capacity is refused", change: "UPDATE trek_inventory SET capacity = 100",
			wantCode: "42501"}, // insufficient_privilege
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			_, err := pool.Exec(t.Context(), tt.change+" WHERE trek_id = $1", spacewalk)
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}

func TestHoldTrekLines(t *testing.T) {
	tests := []struct {
		name     string
		lines    string // VALUES for hold_trek, with $1 for the hold's ID
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "two treks are accepted", lines: "($1, '" + spacewalk + "', 2, 100), ($1, '" + observatory + "', 1, 100)"},
		{name: "the same trek twice is refused", wantCode: "23505",
			lines: "($1, '" + spacewalk + "', 1, 100), ($1, '" + spacewalk + "', 1, 100)"},
		{name: "0 places is refused", lines: "($1, '" + spacewalk + "', 0, 100)", wantCode: "23514"},
		{name: "price of 0 is refused", lines: "($1, '" + spacewalk + "', 1, 0)", wantCode: "23514"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			id, err := insertHold(t, pool, elena, "key-1")
			if err != nil {
				t.Fatal(err)
			}
			_, err = pool.Exec(t.Context(), "INSERT INTO hold_trek (hold_id, trek_id, places, price) VALUES "+tt.lines, id)
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}
