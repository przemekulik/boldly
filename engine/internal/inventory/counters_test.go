// Integration tests for the inventory counters (migration 00002) and how the seed fills them.

package inventory

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// The seed gives every voyage exactly the cabin classes of its own starship, all cabins free.
func TestSeedGivesEachVoyageItsShipsCabinClassesAllFree(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)

	// Each query counts rows that break the rule; all must be 0.
	checks := []struct {
		name  string
		query string
	}{
		{
			name: "a row pairs a voyage with another ship's cabin class",
			query: `SELECT count(*) FROM cabin_inventory i
				JOIN voyage v ON v.id = i.voyage_id
				JOIN cabin_class c ON c.id = i.cabin_class_id
				WHERE c.starship_id <> v.starship_id`,
		},
		{
			name: "a voyage misses a cabin class of its ship",
			query: `SELECT count(*) FROM voyage v
				JOIN cabin_class c ON c.starship_id = v.starship_id
				LEFT JOIN cabin_inventory i ON i.voyage_id = v.id AND i.cabin_class_id = c.id
				WHERE i.voyage_id IS NULL`,
		},
		{
			name: "a row isn't all free, with capacity = the class's cabin count",
			query: `SELECT count(*) FROM cabin_inventory i
				JOIN cabin_class c ON c.id = i.cabin_class_id
				WHERE i.capacity <> c.cabin_count OR i.held <> 0 OR i.booked <> 0`,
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
}

// Postgres itself refuses counters that sell more cabins than exist, or go below 0, whatever the Go code does.
func TestCountersOutOfRangeAreRefused(t *testing.T) {
	// The Flag Suites of the Tau Ceti Frontier Expedition: capacity 2.
	const row = `voyage_id = '00000003-0000-7000-8000-000000000002'
		AND cabin_class_id = '00000004-0000-7000-8000-000000000003'`
	tests := []struct {
		name string
		set  string
	}{
		{name: "held and booked over capacity", set: "held = 1, booked = 2"},
		{name: "held below 0", set: "held = -1"},
		{name: "booked below 0", set: "booked = -1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			_, err := pool.Exec(t.Context(), "UPDATE cabin_inventory SET "+tt.set+" WHERE "+row)

			// errors.AsType finds a *pgconn.PgError inside err: Postgres's own error, with its code.
			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != "23514" { // 23514: check_violation
				t.Errorf("got %v, want a check violation (23514)", err)
			}
		})
	}
}
