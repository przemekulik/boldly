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

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// run must start the engine, and when told to stop, finish within a few seconds without an error,
// logging that it started and that it is shutting down.
func TestRunStopsCleanly(t *testing.T) {
	// t.Setenv sets a setting for this test only, and restores it afterwards.
	t.Setenv("BOLDLY_ENGINE_DATABASE_URL", testdb.URL(t, testdb.Seeded))
	port := freePort(t)
	t.Setenv("BOLDLY_ENGINE_PORT", port)

	// stop flips ctx to "stop": for run, the same as Ctrl+C.
	ctx, stop := context.WithCancel(context.Background())
	var logs bytes.Buffer // run's logger writes here, so we can check its lines at the end
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	done := make(chan error, 1)
	go func() { done <- run(ctx, logger) }() // run the engine in the background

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
	// database connection open, so it also checks shutdown step 3.
}

// run must return an error (not start, and not crash) when BOLDLY_ENGINE_DATABASE_URL is empty.
func TestRunWithoutDatabaseURL(t *testing.T) {
	t.Setenv("BOLDLY_ENGINE_DATABASE_URL", "")
	err := run(context.Background(), discard)
	if err == nil {
		t.Fatal("run did not return an error when BOLDLY_ENGINE_DATABASE_URL is empty")
	}
	if !strings.Contains(err.Error(), "BOLDLY_ENGINE_DATABASE_URL is not set") {
		t.Fatalf("run returned the wrong error: %v", err)
	}
}

// --- Helpers ---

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
