// Unit tests for answering the engine's errors (engine_error.go). No engine needed.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// The client hears about their own input and about what doesn't exist, with the engine's message; everything else
// is our fault and stays hidden.
func TestClientProblem(t *testing.T) {
	tests := []struct {
		name       string
		err        error // the error the engine client returned
		wantOK     bool  // the client should hear about it
		wantStatus int
		wantDetail string
	}{
		{name: "bad input gives 400 with the engine's message",
			err:    connect.NewError(connect.CodeInvalidArgument, errors.New(`voyage id "abc" is not a UUID`)),
			wantOK: true, wantStatus: 400, wantDetail: `voyage id "abc" is not a UUID`},
		{name: "not found gives 404 with the engine's message",
			err:    connect.NewError(connect.CodeNotFound, errors.New(`voyage "x" not found`)),
			wantOK: true, wantStatus: 404, wantDetail: `voyage "x" not found`},
		{name: "no valid customer gives 401 with the engine's message",
			err:    connect.NewError(connect.CodeUnauthenticated, errors.New("unknown customer")),
			wantOK: true, wantStatus: 401, wantDetail: "unknown customer"},
		{name: "a state that doesn't allow it gives 409 with the engine's message",
			err:    connect.NewError(connect.CodeFailedPrecondition, errors.New("not enough cabins left")),
			wantOK: true, wantStatus: 409, wantDetail: "not enough cabins left"},
		{name: "a key reused for a different request gives 422 with the engine's message",
			err:    connect.NewError(connect.CodeAlreadyExists, errors.New("idempotency_key was already used")),
			wantOK: true, wantStatus: 422, wantDetail: "idempotency_key was already used"},
		{name: "a wrapped engine error is still recognised",
			err:    fmt.Errorf("get voyage: %w", connect.NewError(connect.CodeNotFound, errors.New(`voyage "x" not found`))),
			wantOK: true, wantStatus: 404, wantDetail: `voyage "x" not found`},
		{name: "the engine's own failure is ours to hide",
			err: connect.NewError(connect.CodeInternal, errors.New("internal error"))},
		{name: "engine not reachable is ours to hide (engineUnavailable picks its status)",
			err: connect.NewError(connect.CodeUnavailable, errors.New("connection refused"))},
		{name: "an error that isn't from the engine is ours to hide",
			err: errors.New("something else broke")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problem, ok := clientProblem(tt.err)

			if ok != tt.wantOK {
				t.Fatalf("got ok %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if problem.Status != tt.wantStatus {
				t.Errorf("got status %d, want %d", problem.Status, tt.wantStatus)
			}
			if problem.Title == "" {
				t.Error("got no title, want one (Problem Details requires it)")
			}
			if problem.Detail == nil || *problem.Detail != tt.wantDetail {
				t.Errorf("got detail %v, want %q", problem.Detail, tt.wantDetail)
			}
		})
	}
}

// Only "could not reach the engine" counts as unavailable, also when wrapped; other failures stay 500.
func TestEngineUnavailable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "engine not reachable is unavailable",
			err: connect.NewError(connect.CodeUnavailable, errors.New("connection refused")), want: true},
		{name: "a wrapped unavailable error is still recognised",
			err: fmt.Errorf("list voyages: %w", connect.NewError(connect.CodeUnavailable, errors.New("connection refused"))), want: true},
		{name: "an engine that answered too late is not unavailable",
			err: connect.NewError(connect.CodeDeadlineExceeded, errors.New("timeout"))},
		{name: "the engine's own failure is not unavailable",
			err: connect.NewError(connect.CodeInternal, errors.New("internal error"))},
		{name: "an error that isn't from the engine is not unavailable",
			err: errors.New("something else broke")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := engineUnavailable(tt.err); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// The real engine client, with a time limit, reports an engine that answers too late as too slow, not as
// unreachable or as our own failure. A fake engine server waits longer than the limit (50 ms here, 10 s in main.go).
func TestSlowEngineIsTooSlowForTheRealClient(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // wait until the client gives up and hangs up; never answer
	}))
	defer slow.Close()

	engine := catalogv1connect.NewCatalogServiceClient(&http.Client{Timeout: 50 * time.Millisecond}, slow.URL)
	_, err := engine.ListVoyages(context.Background(), connect.NewRequest(&catalogv1.ListVoyagesRequest{}))

	if !engineTooSlow(err) {
		t.Errorf("got %v (code %v), want it to count as too slow", err, connect.CodeOf(err))
	}
	if engineUnavailable(err) {
		t.Errorf("got %v counted as unavailable, want only too slow", err)
	}
}
