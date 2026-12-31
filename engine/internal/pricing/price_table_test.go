// Integration tests for the price tables (migration 00011): the rules Postgres itself keeps, what the engine may do
// with them, and how the seed fills them.

package pricing

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// Seed IDs used below: the Cygnus X-1 voyage, its Berth, and its Frontier spacewalk.
const (
	tauCeti   = "00000003-0000-7000-8000-000000000002"
	berth     = "00000004-0000-7000-8000-000000000001"
	spacewalk = "00000006-0000-7000-8000-000000000002"
)

// pgCode is the Postgres error code inside err, or "" if err is no Postgres error.
func pgCode(err error) string {
	// AsType looks for an error of this type inside err, which may be wrapped in others.
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

func TestSeedPricesEverythingOnSaleInAllCurrencies(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)

	// Each query counts what breaks the rule; all must be 0.
	checks := []struct {
		name  string
		query string
	}{
		{
			name: "a cabin class on sale without all 3 fares",
			query: `SELECT count(*) FROM cabin_inventory i WHERE 3 <> (SELECT count(*) FROM fare f
				WHERE f.voyage_id = i.voyage_id AND f.cabin_class_id = i.cabin_class_id)`,
		},
		{
			name: "a fare for a cabin class that isn't on the voyage's ship",
			query: `SELECT count(*) FROM fare f LEFT JOIN cabin_inventory i
				ON i.voyage_id = f.voyage_id AND i.cabin_class_id = f.cabin_class_id
				WHERE i.voyage_id IS NULL`,
		},
		{
			name: "a trek without all 3 prices",
			query: `SELECT count(*) FROM trek t WHERE 3 <> (SELECT count(*) FROM trek_price p
				WHERE p.trek_id = t.id)`,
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

// One known price of each kind, so a seed that stores whole euros instead of hundredths fails.
func TestSeedStoresPricesInHundredths(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	var fare, place int64
	err := pool.QueryRow(t.Context(), `SELECT
		(SELECT amount FROM fare WHERE voyage_id = $1 AND cabin_class_id = $2 AND currency = 'EUR'),
		(SELECT amount FROM trek_price WHERE trek_id = $3 AND currency = 'CRD')`, tauCeti, berth, spacewalk).
		Scan(&fare, &place)
	if err != nil {
		t.Fatal(err)
	}
	if fare != 120000 || place != 60000 {
		t.Errorf("got Berth %d and spacewalk %d, want 120000 (1,200 EUR) and 60000 (600 CRD)", fare, place)
	}
}

// Each case adds one row for the Berth or the spacewalk, whose prices were removed first. As the owner, because the
// engine may not set prices.
func TestAddingPrices(t *testing.T) {
	const (
		fare  = "INSERT INTO fare (voyage_id, cabin_class_id, currency, amount) VALUES "
		place = "INSERT INTO trek_price (trek_id, currency, amount) VALUES "
		// The start of a row: what the price is for.
		cabinRow = "('" + tauCeti + "', '" + berth + "', "
		trekRow  = "('" + spacewalk + "', "
	)
	tests := []struct {
		name     string
		stmt     string
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "fares in two currencies are accepted",
			stmt: fare + cabinRow + "'EUR', 1), " + cabinRow + "'USD', 1)"},
		{name: "two fares in one currency are refused", wantCode: "23505", // unique_violation
			stmt: fare + cabinRow + "'EUR', 1), " + cabinRow + "'EUR', 2)"},
		{name: "fare in an unknown currency is refused", wantCode: "23514", // check_violation
			stmt: fare + cabinRow + "'GBP', 1)"},
		{name: "fare of 0 is refused", stmt: fare + cabinRow + "'EUR', 0)", wantCode: "23514"},
		{name: "trek prices in two currencies are accepted",
			stmt: place + trekRow + "'EUR', 1), " + trekRow + "'USD', 1)"},
		{name: "two trek prices in one currency are refused", wantCode: "23505",
			stmt: place + trekRow + "'EUR', 1), " + trekRow + "'EUR', 2)"},
		{name: "trek price in an unknown currency is refused", stmt: place + trekRow + "'GBP', 1)", wantCode: "23514"},
		{name: "trek price of 0 is refused", stmt: place + trekRow + "'EUR', 0)", wantCode: "23514"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner := testdb.Owner(t, testdb.New(t, testdb.Seeded))
			if _, err := owner.Exec(t.Context(), "TRUNCATE fare, trek_price"); err != nil {
				t.Fatal(err)
			}
			_, err := owner.Exec(t.Context(), tt.stmt)
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}

// The engine's own user reads prices and changes none (42501: insufficient_privilege).
func TestEngineUserCannotChangePrices(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	for _, stmt := range []string{
		"UPDATE fare SET amount = 1", "DELETE FROM fare",
		"UPDATE trek_price SET amount = 1", "DELETE FROM trek_price",
	} {
		if _, err := pool.Exec(t.Context(), stmt); pgCode(err) != "42501" {
			t.Errorf("%s: got %v, want permission denied (42501)", stmt, err)
		}
	}
}
