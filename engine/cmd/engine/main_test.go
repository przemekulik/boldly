// Tests for run (main.go): starting and stopping the engine.

package main

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// run must start the engine, and when told to stop, finish within a few seconds without an error.
func TestRunStopsCleanly(t *testing.T) {
	// t.Setenv sets a setting for this test only, and restores it afterwards.
	t.Setenv("DATABASE_URL", testdb.URL(t, testdb.Seeded))
	port := freePort(t)
	t.Setenv("ENGINE_PORT", port)

	// stop flips ctx to "stop": for run, the same as Ctrl+C.
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx) }() // run the engine in the background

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
	// After this test, testdb deletes the test database. That fails if run left a
	// database connection open, so it also checks shutdown step 3.
}

// run must return an error (not start, and not crash) when DATABASE_URL is empty.
func TestRunWithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	err := run(context.Background())
	if err == nil {
		t.Fatal("run did not return an error when DATABASE_URL is empty")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL is not set") {
		t.Fatalf("run returned the wrong error: %v", err)
	}
}

// --- Helpers ---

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
