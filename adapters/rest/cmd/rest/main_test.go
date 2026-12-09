// Tests for run (main.go): starting and stopping the REST adapter. No engine needed, so they also run in task
// test-quick.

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
)

// run must start the adapter, and when told to stop, finish within a few seconds without an error, logging that
// it started and that it is shutting down.
func TestRunStopsCleanly(t *testing.T) {
	port := freePort(t)
	cfg := config{host: "127.0.0.1", port: port, engineURL: "http://localhost:8080", logLevel: slog.LevelInfo}

	// stop flips ctx to "stop": for run, the same as Ctrl+C.
	ctx, stop := context.WithCancel(t.Context())
	var logs bytes.Buffer // run's logger writes here, so we can check its lines at the end
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg, slog.New(slog.NewJSONHandler(&logs, nil))) }()

	// Wait until the adapter answers, so we know it really started.
	waitUntilServing(t, "http://127.0.0.1:"+port+"/v1/openapi.yaml")

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned an error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop within 5 seconds")
	}

	for _, msg := range []string{"rest adapter listening", "rest adapter shutting down"} {
		if !strings.Contains(logs.String(), `"msg":"`+msg+`"`) {
			t.Errorf("log has no %q line; got:\n%s", msg, logs.String())
		}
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

// waitUntilServing retries a GET until it gets HTTP 200, for at most 5 seconds.
func waitUntilServing(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Get(url)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("adapter did not answer %s within 5 seconds", url)
}

// A password in the engine's URL never reaches the log; a URL without one is logged as it is.
func TestRedacted(t *testing.T) {
	tests := []struct{ name, url, want string }{
		{name: "password is hidden", url: "https://svc:secret@engine.internal", want: "https://svc:xxxxx@engine.internal"},
		{name: "URL without password is unchanged", url: "http://engine:8080", want: "http://engine:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redacted(tt.url); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
