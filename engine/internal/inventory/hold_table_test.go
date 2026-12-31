// Integration tests for the hold tables (migrations 00005 and 00012): the rules Postgres itself keeps, whatever the Go
// code does.

package inventory

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// Seed IDs used below: Elena Marsh and Dask Pell, and the Cygnus X-1 voyage's Berth and Flag Suite.
const (
	elena     = "00000005-0000-7000-8000-000000000001"
	dask      = "00000005-0000-7000-8000-000000000002"
	berth     = "00000004-0000-7000-8000-000000000001"
	flagSuite = "00000004-0000-7000-8000-000000000003"
)

// insertHold adds an active hold for customer with key, expiring in 15 minutes, and returns its ID.
func insertHold(t *testing.T, pool *pgxpool.Pool, customer, key string) (string, error) {
	t.Helper()
	var id string
	err := pool.QueryRow(t.Context(), `INSERT INTO hold (customer_id, voyage_id, idempotency_key, currency, expires_at)
		VALUES ($1, $2, $3, 'EUR', now() + interval '15 minutes') RETURNING id`, customer, tauCeti, key).Scan(&id)
	return id, err
}

// pgCode is the Postgres error code inside err, or "" if err is no Postgres error.
func pgCode(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

func TestIdempotencyKeyIsUniquePerCustomer(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	if _, err := insertHold(t, pool, elena, "key-1"); err != nil {
		t.Fatal(err)
	}

	// The same key from the same customer is refused (23505: unique_violation): a retry must find the first hold.
	if _, err := insertHold(t, pool, elena, "key-1"); pgCode(err) != "23505" {
		t.Errorf("same customer, same key: got %v, want unique violation (23505)", err)
	}
	// Keys are the client's own, so two customers may happen to pick the same one.
	if _, err := insertHold(t, pool, dask, "key-1"); err != nil {
		t.Errorf("other customer, same key: got %v, want it accepted", err)
	}
}

func TestHoldCabinLines(t *testing.T) {
	tests := []struct {
		name     string
		lines    string // VALUES for hold_cabin, with $1 for the hold's ID
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "two classes are accepted", lines: "($1, '" + berth + "', 2, 100), ($1, '" + flagSuite + "', 1, 100)"},
		{name: "the same class twice is refused", wantCode: "23505",
			lines: "($1, '" + berth + "', 1, 100), ($1, '" + berth + "', 1, 100)"},
		{name: "0 cabins is refused", lines: "($1, '" + berth + "', 0, 100)", wantCode: "23514"},
		{name: "price of 0 is refused", lines: "($1, '" + berth + "', 1, 0)", wantCode: "23514"},
		{name: "no price is refused", lines: "($1, '" + berth + "', 1, NULL)", wantCode: "23502"}, // not_null_violation
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			id, err := insertHold(t, pool, elena, "key-1")
			if err != nil {
				t.Fatal(err)
			}
			_, err = pool.Exec(t.Context(),
				"INSERT INTO hold_cabin (hold_id, cabin_class_id, cabins, price) VALUES "+tt.lines, id)
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}

// Holds change status, nothing else, and are never removed (42501: insufficient_privilege).
func TestEngineUserCanOnlyChangeAHoldsStatus(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	if _, err := insertHold(t, pool, elena, "key-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE hold SET status = 'released'"); err != nil {
		t.Errorf("status: got %v, want it accepted", err)
	}
	for _, stmt := range []string{
		"UPDATE hold SET expires_at = now() + interval '1 year'", "UPDATE hold SET customer_id = '" + dask + "'",
		"UPDATE hold SET currency = 'USD'", "DELETE FROM hold",
		"UPDATE hold_cabin SET price = 1", "UPDATE hold_cabin SET cabins = 9", "DELETE FROM hold_cabin",
		"UPDATE hold_trek SET price = 1", "DELETE FROM hold_trek",
	} {
		if _, err := pool.Exec(t.Context(), stmt); pgCode(err) != "42501" {
			t.Errorf("%s: got %v, want permission denied (42501)", stmt, err)
		}
	}
}
