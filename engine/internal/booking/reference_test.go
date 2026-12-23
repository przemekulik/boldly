// Tests for the booking reference (reference.go): newReference without a database, insertBooking against a test
// database.

package booking

import (
	"regexp"
	"testing"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

func TestNewReferenceGivesTheRightFormatAndVaries(t *testing.T) {
	format := regexp.MustCompile(`^BLD-[0-9A-HJKMNP-TV-Z]{5}$`) // the same as the booking table's check
	seen := map[string]bool{}
	for range 1000 {
		r := newReference()
		if !format.MatchString(r) {
			t.Fatalf("got %q, want BLD- and 5 characters without I, L, O and U", r)
		}
		seen[r] = true
	}
	// Among 33 million, 1000 draws may repeat one by chance, but never this many.
	if len(seen) < 990 {
		t.Errorf("got %d different references in 1000 draws, want nearly all different", len(seen))
	}
}

func TestInsertBookingWithTakenReferenceDrawsAgain(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	const taken, free = "BLD-7Q4K2", "BLD-0AZ9T"
	if _, err := insertBookingRow(t, pool, taken, dask, insertHold(t, pool, dask, "hold-1"), "key-1"); err != nil {
		t.Fatal(err)
	}
	params := db.InsertBookingParams{
		CustomerID: elena, VoyageID: tauCeti, HoldID: insertHold(t, pool, elena, "hold-1"), IdempotencyKey: "key-1",
		Currency: "EUR",
	}

	// In one transaction, as when confirming: it must still work after the taken reference.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	draws := []string{taken, free}
	row, err := insertBooking(t.Context(), db.New(tx), params, func() string {
		next := draws[0]
		draws = draws[1:]
		return next
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}

	var saved string
	if err := pool.QueryRow(t.Context(), "SELECT reference FROM booking WHERE id = $1", row.ID).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if row.Reference != free || saved != free {
		t.Errorf("got %s, saved %s; want %s", row.Reference, saved, free)
	}
}

func TestInsertBookingWithEveryReferenceTakenGivesUp(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	const taken = "BLD-7Q4K2"
	if _, err := insertBookingRow(t, pool, taken, dask, insertHold(t, pool, dask, "hold-1"), "key-1"); err != nil {
		t.Fatal(err)
	}
	params := db.InsertBookingParams{
		CustomerID: elena, VoyageID: tauCeti, HoldID: insertHold(t, pool, elena, "hold-1"), IdempotencyKey: "key-1",
		Currency: "EUR",
	}

	draws := 0
	_, err := insertBooking(t.Context(), db.New(pool), params, func() string { draws++; return taken })
	if err == nil || draws != maxReferenceDraws {
		t.Errorf("got error %v after %d draws, want an error after %d", err, draws, maxReferenceDraws)
	}
}
