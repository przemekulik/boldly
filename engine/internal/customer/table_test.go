// Integration tests for the customer table (migration 00003) and the seed's customers.

package customer

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// The seed's four customers, names stored exactly as written, the single name with no family name.
func TestSeedGivesFourCustomersWithNamesAsWritten(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)

	type name struct {
		Given  string
		Family *string // nil: no family name (NULL)
	}
	rows, err := pool.Query(t.Context(), "SELECT given_name, family_name FROM customer ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	// pgx.RowToStructByPos fills each struct's fields from the columns, in order.
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[name])
	if err != nil {
		t.Fatal(err)
	}

	family := func(s string) *string { return &s }
	want := []name{
		{"Elena", family("Marsh")},
		{"Dask", family("Pell")},
		{"Dravek", family("of the Long Valley")}, // spaces survive unchanged
		{"K'Lunae", nil},                         // and so does an apostrophe
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("customers (-want +got):\n%s", diff)
	}
}

// Postgres itself refuses empty names; a missing family name is NULL.
func TestCustomerNames(t *testing.T) {
	tests := []struct {
		name      string
		values    string // given_name, family_name
		wantError bool   // a check violation (23514)
	}{
		{name: "empty given name is refused", values: "'', 'Marsh'", wantError: true},
		{name: "empty family name is refused", values: "'Elena', ''", wantError: true},
		{name: "no family name (NULL) is accepted", values: "'Ilun', NULL", wantError: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Empty)
			_, err := pool.Exec(t.Context(), "INSERT INTO customer (given_name, family_name) VALUES ("+tt.values+")")

			pgErr, isPgErr := errors.AsType[*pgconn.PgError](err)
			refused := isPgErr && pgErr.Code == "23514" // check_violation
			if refused != tt.wantError || (err != nil && !refused) {
				t.Errorf("got %v, want a check violation: %v", err, tt.wantError)
			}
		})
	}
}
