// Unit tests for answering the engine's errors (engine_error.go). No engine needed.

package main

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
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
