// Integration tests for the queries that place and release holds (engine/queries/inventory.sql): the ones whose
// answer carries a rule, not just data.

package inventory

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// constellationBerth is a cabin class of another ship, so not on the Cygnus X-1 voyage.
const constellationBerth = "00000004-0000-7000-8000-000000000004"

func TestClaimCabinsTakesOnlyWhatIsLeft(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	claim := func(n int32) int64 {
		t.Helper()
		changed, err := q.ClaimCabins(t.Context(), db.ClaimCabinsParams{N: n, VoyageID: tauCeti, CabinClassID: flagSuite})
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}

	// The Flag Suite has 2 cabins on this voyage.
	if got := claim(2); got != 1 {
		t.Errorf("claiming the last 2: got %d rows changed, want 1", got)
	}
	if got := claim(1); got != 0 {
		t.Errorf("claiming 1 more: got %d rows changed, want 0 (no room)", got)
	}
	left, err := q.ListVoyageAvailability(t.Context(), tauCeti)
	if err != nil {
		t.Fatal(err)
	}
	if left[2].CabinClassID != flagSuite || left[2].CabinsLeft != 0 {
		t.Errorf("got %+v, want the Flag Suite with 0 left, not below", left[2])
	}
}

func TestInsertHoldWithUsedKeyGivesNoRow(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	params := db.InsertHoldParams{
		CustomerID: elena, VoyageID: tauCeti, IdempotencyKey: "key-1", Currency: "EUR", TtlSeconds: 900,
	}

	first, err := q.InsertHold(t.Context(), params)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.InsertHold(t.Context(), params); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("same key again: got %v, want no row (pgx.ErrNoRows)", err)
	}
	// GetHoldByKey finds the first hold, for comparing a retry with it.
	found, err := q.GetHoldByKey(t.Context(), db.GetHoldByKeyParams{CustomerID: elena, IdempotencyKey: "key-1"})
	if err != nil || found.ID != first.ID {
		t.Errorf("got %+v, %v; want the first hold %s", found, err, first.ID)
	}
}

func TestCountVoyageCabinClassesCountsOnlyThisShipsClasses(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	n, err := q.CountVoyageCabinClasses(t.Context(), db.CountVoyageCabinClassesParams{
		VoyageID:      tauCeti,
		CabinClassIds: []string{berth, flagSuite, constellationBerth},
	})
	if err != nil || n != 2 {
		t.Errorf("got %d, %v; want 2 (the other ship's class doesn't count)", n, err)
	}
}

// insertHoldExpiring adds a hold for Elena with key and status, expiring at now() + in (e.g. "-5 minutes" for one
// whose time is up), and returns its ID. It was made an hour ago, so an expiry in the past still comes after it.
func insertHoldExpiring(t *testing.T, pool *pgxpool.Pool, key, status, in string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(t.Context(), `INSERT INTO hold
		(customer_id, voyage_id, idempotency_key, status, currency, created_at, expires_at)
		VALUES ($1, $2, $3, $4, 'EUR', now() - interval '1 hour', now() + $5::interval) RETURNING id`,
		elena, tauCeti, key, status, in).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// beginTx starts a transaction that is rolled back when the test ends, unless it was committed before.
func beginTx(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// t.Cleanup runs after the test, like defer at the end of the test function; context.Background because the
	// test's own context is already cancelled by then.
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

func TestLockExpiredHoldPicksOnlyExpiredActiveUnlockedHolds(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	q := db.New(pool)
	expired := insertHoldExpiring(t, pool, "expired", "active", "-5 minutes")
	insertHoldExpiring(t, pool, "not-yet", "active", "10 minutes")
	insertHoldExpiring(t, pool, "confirmed", "confirmed", "-20 minutes")
	locked := insertHoldExpiring(t, pool, "locked", "active", "-10 minutes") // expired longest, so first in line

	// Another transaction (like a customer confirming it) holds the lock on the longest-expired hold.
	other := beginTx(t, pool)
	if _, err := other.Exec(t.Context(), "SELECT 1 FROM hold WHERE id = $1 FOR UPDATE", locked); err != nil {
		t.Fatal(err)
	}

	// The lock skips that hold instead of waiting for it, and gets the other expired one.
	first := beginTx(t, pool)
	got, err := q.WithTx(first).LockExpiredHold(t.Context(), nil)
	if err != nil || got.ID != expired || got.CustomerID != elena || got.VoyageID != tauCeti {
		t.Fatalf("got %+v, %v; want hold %s of Elena on the Cygnus X-1 voyage", got, err, expired)
	}

	// With both expired holds locked, nothing is left: not the one whose time isn't up, not the confirmed one.
	if got, err := q.WithTx(beginTx(t, pool)).LockExpiredHold(t.Context(), nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("got %+v, %v; want no row (pgx.ErrNoRows)", got, err)
	}
}

func TestReleaseCabinsGivesClaimedCabinsBack(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	claim := db.ClaimCabinsParams{N: 2, VoyageID: tauCeti, CabinClassID: flagSuite}
	if _, err := q.ClaimCabins(t.Context(), claim); err != nil {
		t.Fatal(err)
	}

	changed, err := q.ReleaseCabins(t.Context(), db.ReleaseCabinsParams{N: 2, VoyageID: tauCeti, CabinClassID: flagSuite})
	if err != nil || changed != 1 {
		t.Fatalf("got %d rows changed, %v; want 1", changed, err)
	}
	left, err := q.ListVoyageAvailability(t.Context(), tauCeti)
	if err != nil {
		t.Fatal(err)
	}
	if left[2].CabinClassID != flagSuite || left[2].CabinsLeft != 2 {
		t.Errorf("got %+v, want the Flag Suite with all 2 cabins left again", left[2])
	}
}

func TestReleaseCabinsOfClassNotOnVoyageChangesNothing(t *testing.T) {
	q := db.New(testdb.New(t, testdb.Seeded))
	params := db.ReleaseCabinsParams{N: 1, VoyageID: tauCeti, CabinClassID: constellationBerth}
	changed, err := q.ReleaseCabins(t.Context(), params)
	if err != nil || changed != 0 {
		t.Errorf("got %d rows changed, %v; want 0 (no counter row to change)", changed, err)
	}
}

func TestReleaseHoldReleasesOnlyAnActiveHold(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	q := db.New(pool)
	id := insertHoldExpiring(t, pool, "key-1", "active", "-5 minutes")

	if changed, err := q.ReleaseHold(t.Context(), id); err != nil || changed != 1 {
		t.Errorf("first release: got %d rows changed, %v; want 1", changed, err)
	}
	if changed, err := q.ReleaseHold(t.Context(), id); err != nil || changed != 0 {
		t.Errorf("second release: got %d rows changed, %v; want 0 (already released)", changed, err)
	}
}
