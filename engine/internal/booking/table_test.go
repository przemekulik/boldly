// Integration tests for the booking tables (migrations 00006, 00007, 00010 and 00013): the rules Postgres itself
// keeps, whatever the Go code does.

package booking

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// Seed IDs used below: Elena Marsh and Dask Pell, the Cygnus X-1 voyage and its Berth.
const (
	elena   = "00000005-0000-7000-8000-000000000001"
	dask    = "00000005-0000-7000-8000-000000000002"
	tauCeti = "00000003-0000-7000-8000-000000000002"
	berth   = "00000004-0000-7000-8000-000000000001"
)

// insertHold adds a hold for customer with key, and returns its ID.
func insertHold(t *testing.T, pool *pgxpool.Pool, customer, key string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(t.Context(), `INSERT INTO hold (customer_id, voyage_id, idempotency_key, currency, expires_at)
		VALUES ($1, $2, $3, 'EUR', now() + interval '15 minutes') RETURNING id`, customer, tauCeti, key).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// insertBookingRow adds a booking of the hold for customer, and returns its ID.
func insertBookingRow(t *testing.T, pool *pgxpool.Pool, reference, customer, hold, key string) (string, error) {
	t.Helper()
	var id string
	err := pool.QueryRow(t.Context(), `INSERT INTO booking
		(reference, customer_id, voyage_id, hold_id, idempotency_key, currency)
		VALUES ($1, $2, $3, $4, $5, 'EUR') RETURNING id`, reference, customer, tauCeti, hold, key).Scan(&id)
	return id, err
}

// pgCode is the Postgres error code inside err, or "" if err is no Postgres error.
func pgCode(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

// Each case adds a second booking next to Elena's BLD-7Q4K2, which came from her first hold with key-1.
func TestSecondBooking(t *testing.T) {
	const uniqueViolation = "23505"
	tests := []struct {
		name           string
		reference      string
		customer       string
		sameHold       bool // use the first booking's hold instead of a new one
		key            string
		wantConstraint string // the rule that refuses it; "" for accepted
	}{
		{name: "everything different is accepted", reference: "BLD-0AZ9T", customer: elena, key: "key-2"},
		{name: "same hold is refused", reference: "BLD-0AZ9T", customer: elena, sameHold: true, key: "key-2",
			wantConstraint: "booking_hold_id_key"},
		{name: "same reference is refused", reference: "BLD-7Q4K2", customer: elena, key: "key-2",
			wantConstraint: "booking_reference_key"},
		{name: "same key from the same customer is refused", reference: "BLD-0AZ9T", customer: elena, key: "key-1",
			wantConstraint: "booking_customer_id_idempotency_key_key"},
		{name: "same key from another customer is accepted", reference: "BLD-0AZ9T", customer: dask, key: "key-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			hold := insertHold(t, pool, elena, "hold-1")
			if _, err := insertBookingRow(t, pool, "BLD-7Q4K2", elena, hold, "key-1"); err != nil {
				t.Fatal(err)
			}
			if !tt.sameHold {
				hold = insertHold(t, pool, tt.customer, "hold-2")
			}

			_, err := insertBookingRow(t, pool, tt.reference, tt.customer, hold, tt.key)

			if tt.wantConstraint == "" {
				if err != nil {
					t.Errorf("got %v, want it accepted", err)
				}
				return
			}
			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != uniqueViolation || pgErr.ConstraintName != tt.wantConstraint {
				t.Errorf("got %v, want it refused by %s", err, tt.wantConstraint)
			}
		})
	}
}

func TestReferenceInWrongFormatIsRefused(t *testing.T) {
	tests := []struct{ name, reference string }{
		{name: "no prefix is refused", reference: "7Q4K2"},
		{name: "4 characters is refused", reference: "BLD-7Q4K"},
		{name: "6 characters is refused", reference: "BLD-7Q4K2X"},
		{name: "small letters are refused", reference: "BLD-7q4k2"},
		{name: "I is refused", reference: "BLD-7Q4KI"},
		{name: "L is refused", reference: "BLD-7Q4KL"},
		{name: "O is refused", reference: "BLD-7Q4KO"},
		{name: "U is refused", reference: "BLD-7Q4KU"},
	}
	pool := testdb.New(t, testdb.Seeded) // shared: a refused booking leaves nothing behind
	hold := insertHold(t, pool, elena, "hold-1")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 23514: check_violation
			if _, err := insertBookingRow(t, pool, tt.reference, elena, hold, "key-1"); pgCode(err) != "23514" {
				t.Errorf("got %v, want the format check to refuse it (23514)", err)
			}
		})
	}
}

func TestBookingLines(t *testing.T) {
	const (
		cabins     = "INSERT INTO booking_cabin (booking_id, cabin_class_id, cabins, price) VALUES "
		treks      = "INSERT INTO booking_trek (booking_id, trek_id, places, price) VALUES "
		travellers = "INSERT INTO traveller (booking_id, seq, given_name, family_name) VALUES "
	)
	tests := []struct {
		name     string
		stmt     string // $1 is the booking's ID
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "one class is accepted", stmt: cabins + "($1, '" + berth + "', 2, 120000)"},
		{name: "the same class twice is refused", wantCode: "23505",
			stmt: cabins + "($1, '" + berth + "', 1, 120000), ($1, '" + berth + "', 1, 120000)"},
		{name: "0 cabins is refused", stmt: cabins + "($1, '" + berth + "', 0, 120000)", wantCode: "23514"},
		{name: "a cabin for free is refused", stmt: cabins + "($1, '" + berth + "', 1, 0)", wantCode: "23514"},
		{name: "a cabin without a price is refused", stmt: cabins + "($1, '" + berth + "', 1, NULL)", wantCode: "23502"},
		{name: "one trek is accepted", stmt: treks + "($1, '" + spacewalk + "', 2, 30000)"},
		{name: "the same trek twice is refused", wantCode: "23505",
			stmt: treks + "($1, '" + spacewalk + "', 1, 30000), ($1, '" + spacewalk + "', 1, 30000)"},
		{name: "0 places is refused", stmt: treks + "($1, '" + spacewalk + "', 0, 30000)", wantCode: "23514"},
		{name: "a place for free is refused", stmt: treks + "($1, '" + spacewalk + "', 1, 0)", wantCode: "23514"},
		{name: "a place without a price is refused", stmt: treks + "($1, '" + spacewalk + "', 1, NULL)", wantCode: "23502"},
		{name: "two travellers, one without a family name, are accepted",
			stmt: travellers + "($1, 1, 'Elena', 'Marsh'), ($1, 2, 'Oru', NULL)"},
		{name: "two people with the same name are accepted",
			stmt: travellers + "($1, 1, 'Elena', 'Marsh'), ($1, 2, 'Elena', 'Marsh')"},
		{name: "the same position twice is refused", wantCode: "23505",
			stmt: travellers + "($1, 1, 'Elena', 'Marsh'), ($1, 1, 'Oru', NULL)"},
		{name: "empty given name is refused", stmt: travellers + "($1, 1, '', 'Marsh')", wantCode: "23514"},
		{name: "empty family name is refused", stmt: travellers + "($1, 1, 'Elena', '')", wantCode: "23514"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			id, err := insertBookingRow(t, pool, "BLD-7Q4K2", elena, insertHold(t, pool, elena, "hold-1"), "key-1")
			if err != nil {
				t.Fatal(err)
			}
			_, err = pool.Exec(t.Context(), tt.stmt, id)
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}

// Each case changes a new booking, which starts as confirmed without a cancelled_at.
func TestBookingStatus(t *testing.T) {
	tests := []struct {
		name     string
		set      string // the SET part of the UPDATE
		wantCode string // Postgres error code; "" for accepted
	}{
		{name: "cancelled with a time is accepted", set: "status = 'cancelled', cancelled_at = now()"},
		{name: "cancelled without a time is refused", set: "status = 'cancelled'", wantCode: "23514"},
		{name: "confirmed with a time is refused", set: "cancelled_at = now()", wantCode: "23514"},
		{name: "unknown status is refused", set: "status = 'lost'", wantCode: "23514"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Seeded)
			id, err := insertBookingRow(t, pool, "BLD-7Q4K2", elena, insertHold(t, pool, elena, "hold-1"), "key-1")
			if err != nil {
				t.Fatal(err)
			}
			var isNew bool
			err = pool.QueryRow(t.Context(),
				"SELECT status = 'confirmed' AND cancelled_at IS NULL FROM booking WHERE id = $1", id).Scan(&isNew)
			if err != nil || !isNew {
				t.Fatalf("got %t, %v; want a new booking confirmed, without a cancelled_at", isNew, err)
			}

			_, err = pool.Exec(t.Context(), "UPDATE booking SET "+tt.set+" WHERE id = $1", id)
			if got := pgCode(err); got != tt.wantCode || (err != nil && got == "") {
				t.Errorf("got %v, want code %q", err, tt.wantCode)
			}
		})
	}
}

// The engine's user may cancel a booking (TestBookingStatus), but change or delete nothing else about it (42501:
// insufficient_privilege).
func TestEngineUserCannotChangeOrDeleteBookings(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	for _, stmt := range []string{
		"UPDATE booking SET reference = 'BLD-00000'", "UPDATE booking SET customer_id = '" + dask + "'",
		"UPDATE booking SET status = 'confirmed', confirmed_at = now()", "UPDATE booking SET currency = 'USD'",
		"DELETE FROM booking",
		"UPDATE booking_cabin SET cabins = 9", "UPDATE booking_cabin SET price = 1", "DELETE FROM booking_cabin",
		"UPDATE booking_trek SET places = 9", "UPDATE booking_trek SET price = 1", "DELETE FROM booking_trek",
		"UPDATE traveller SET given_name = 'Nobody'", "DELETE FROM traveller",
	} {
		if _, err := pool.Exec(t.Context(), stmt); pgCode(err) != "42501" {
			t.Errorf("%s: got %v, want permission denied (42501)", stmt, err)
		}
	}
}
