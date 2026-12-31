// Tests for run (main.go): starting and stopping the engine.

package main

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// run must start the engine, and when told to stop, finish within a few seconds without an error,
// logging that it started and that it is shutting down.
func TestRunStopsCleanly(t *testing.T) {
	port := freePort(t)
	cfg := testConfig(testdb.URL(t, testdb.Seeded), port)

	// stop flips ctx to "stop": for run, the same as Ctrl+C.
	ctx, stop := context.WithCancel(t.Context())
	var logs bytes.Buffer // run's logger writes here, so we can check its lines at the end
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg, logger) }() // run the engine in the background

	// Wait until the engine answers a request, so we know it really started.
	waitUntilServing(t, "http://127.0.0.1:"+port+service+"ListVoyages")

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned an error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop within 5 seconds")
	}

	for _, msg := range []string{"engine listening", "engine shutting down"} {
		if !strings.Contains(logs.String(), `"msg":"`+msg+`"`) {
			t.Errorf("log has no %q line; got:\n%s", msg, logs.String())
		}
	}
	// After this test, testdb deletes the test database. That fails if run left a
	// database connection open, so it also checks shutdown step 4.
}

// run must start the hold-expiry loop: a hold whose time is up is released although no request asks for it.
func TestRunReleasesExpiredHolds(t *testing.T) {
	url := testdb.URL(t, testdb.Seeded)
	pool, err := pgxpool.New(t.Context(), url) // the test's own connections, next to the engine's
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Elena's hold on the Cygnus X-1 voyage (both from the seed), expired 5 minutes ago.
	var id string
	err = pool.QueryRow(t.Context(), `INSERT INTO hold
		(customer_id, voyage_id, idempotency_key, currency, created_at, expires_at)
		VALUES ('00000005-0000-7000-8000-000000000001', '00000003-0000-7000-8000-000000000002', 'key-1', 'EUR',
		        now() - interval '20 minutes', now() - interval '5 minutes') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(ctx, testConfig(url, freePort(t)), discard) }()

	var status string
	for deadline := time.Now().Add(5 * time.Second); status != "released" && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		if err := pool.QueryRow(t.Context(), "SELECT status FROM hold WHERE id = $1", id).Scan(&status); err != nil {
			t.Fatal(err)
		}
	}
	if status != "released" {
		t.Errorf("got status %s after 5 seconds, want released", status)
	}

	stop()
	if err := <-done; err != nil {
		t.Errorf("run returned an error: %v", err)
	}
}

// --- Helpers ---

// testConfig is the settings for one test's engine, built directly (loadConfig is tested in config_test.go). It
// looks for expired holds every 10 ms, so that no test has to wait 30 seconds.
func testConfig(databaseURL, port string) config {
	return config{
		host: "127.0.0.1", databaseURL: databaseURL, port: port, logLevel: slog.LevelInfo,
		holdTTL: 15 * time.Minute, holdExpiryInterval: 10 * time.Millisecond,
	}
}

// discard is a logger that throws every line away, for tests that don't check log lines.
var discard = slog.New(slog.DiscardHandler)

// freePort asks the operating system for a port that nothing is using.
func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0") // port 0 means "any free port"
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// waitUntilServing retries a request until it gets HTTP 200, for at most 5 seconds.
func waitUntilServing(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Post(url, "application/json", strings.NewReader(`{}`))
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("engine did not answer %s within 5 seconds", url)
}
