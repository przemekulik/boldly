// Integration tests for the hold-expiry loop (hold_expiry.go), against a test database.

package inventory

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// waitUntil checks cond every few milliseconds until it is true, and fails the test after 10 seconds. what says what
// the test was waiting for.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("waited 10 s for: %s", what)
}

// waitUntilBlocked waits until one transaction in the test's database waits for a lock another one holds.
func waitUntilBlocked(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	waitUntil(t, "a transaction to wait for a lock", func() bool {
		return count(t, pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 1
	})
}

// setHeldSuites sets the Cygnus X-1 voyage's counter of held Flag Suites, to break it and to repair it.
func setHeldSuites(t *testing.T, pool *pgxpool.Pool, held int) {
	t.Helper()
	_, err := pool.Exec(t.Context(),
		"UPDATE cabin_inventory SET held = $1 WHERE voyage_id = $2 AND cabin_class_id = $3", held, tauCeti, flagSuite)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunHoldExpiryReleasesByItselfAndReturnsOnStop(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan struct{}) // closed when the loop has returned
	go func() {
		defer close(done)
		RunHoldExpiry(ctx, pool, 10*time.Millisecond, slog.New(slog.DiscardHandler))
	}()

	waitUntil(t, "the loop to release the hold", func() bool { return holdStatus(t, pool, id) == "released" })

	stop()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the loop still runs 10 s after stop")
	}
}

func TestReleaseExpiredHoldsReleasesAllInOneRound(t *testing.T) {
	_, pool := newHoldService(t)
	first := insertHoldExpiring(t, pool, "key-1", "active", "-10 minutes")
	second := insertHoldExpiring(t, pool, "key-2", "active", "-5 minutes")

	releaseExpiredHolds(t.Context(), pool, slog.New(slog.DiscardHandler))

	if a, b := holdStatus(t, pool, first), holdStatus(t, pool, second); a != "released" || b != "released" {
		t.Errorf("got %s and %s, want both released", a, b)
	}
}

func TestReleaseExpiredHoldsAfterFailureLogsOnceAndNextRoundReleases(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)
	setHeldSuites(t, pool, 0) // giving 1 back would make it -1, which Postgres refuses
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	releaseExpiredHolds(t.Context(), pool, logger)
	if n := strings.Count(logs.String(), "expired hold not released"); n != 1 || !strings.Contains(logs.String(), id) {
		t.Errorf("got log %q, want one line about hold %s", logs.String(), id)
	}

	setHeldSuites(t, pool, 1)
	releaseExpiredHolds(t.Context(), pool, logger)
	if s := holdStatus(t, pool, id); s != "released" {
		t.Errorf("got status %s after the next round, want released", s)
	}
}

func TestReleaseExpiredHoldsSkipsFailedHoldAndReleasesTheOthers(t *testing.T) {
	svc, pool := newHoldService(t)
	bad := placeExpired(t, svc, pool) // expired 5 minutes ago, so first in line
	setHeldSuites(t, pool, 0)         // giving its Flag Suite back fails, every time
	good := insertHoldExpiring(t, pool, "key-2", "active", "-1 minutes")
	var logs bytes.Buffer

	releaseExpiredHolds(t.Context(), pool, slog.New(slog.NewTextHandler(&logs, nil)))

	if b, g := holdStatus(t, pool, bad), holdStatus(t, pool, good); b != "active" || g != "released" {
		t.Errorf("got the failing hold %s and the other %s, want active and released", b, g)
	}
	if n := strings.Count(logs.String(), "expired hold not released"); n != 1 {
		t.Errorf("got %d error lines, want 1: a failed hold is tried once per round", n)
	}
}

func TestReleaseExpiredHoldsWithoutDatabaseLogsOnceAndEndsTheRound(t *testing.T) {
	_, pool := newHoldService(t)
	pool.Close() // every database call fails from here on
	var logs bytes.Buffer

	releaseExpiredHolds(t.Context(), pool, slog.New(slog.NewTextHandler(&logs, nil)))

	if n := strings.Count(logs.String(), "expired hold not released"); n != 1 {
		t.Errorf("got %d error lines, want 1", n)
	}
}

func TestReleaseExpiredHoldsAfterStopReleasesNothing(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)
	ctx, stop := context.WithCancel(t.Context())
	stop()

	releaseExpiredHolds(ctx, pool, slog.New(slog.DiscardHandler))

	if s := holdStatus(t, pool, id); s != "active" {
		t.Errorf("got status %s, want active: no new release after stop", s)
	}
}

func TestReleaseExpiredHoldsStoppedMidwayFinishesTheHold(t *testing.T) {
	svc, pool := newHoldService(t)
	id := placeExpired(t, svc, pool)

	// Another transaction locks the voyage's counters, so the release gets stuck halfway, waiting for them.
	other := beginTx(t, pool)
	_, err := other.Exec(t.Context(), "SELECT 1 FROM cabin_inventory WHERE voyage_id = $1 FOR UPDATE", tauCeti)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		releaseExpiredHolds(ctx, pool, slog.New(slog.DiscardHandler))
	}()
	waitUntilBlocked(t, pool)

	stop()                                              // stop arrives while the release is stuck
	if err := other.Rollback(t.Context()); err != nil { // the counters are free again
		t.Fatal(err)
	}
	<-done

	if s := holdStatus(t, pool, id); s != "released" {
		t.Errorf("got status %s, want released: stop must not cut off a release in progress", s)
	}
}
