// Unit tests for the trace id of a request (trace.go). No database needed, so they also run in task test-quick.

package telemetry

import (
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

// A valid traceparent header is followed; a missing or malformed one gives a new trace.
func TestWithTrace(t *testing.T) {
	const incoming = "4bf92f3577b34da6a3ce929d0e0e4736" // the trace id inside the valid header below
	tests := []struct {
		name        string
		traceparent string // the header the client sends; empty means none
		wantSame    bool   // the trace id must be the one from the header
	}{
		{name: "valid header is followed", traceparent: "00-" + incoming + "-00f067aa0ba902b7-01", wantSame: true},
		{name: "missing header gives a new trace"},
		{name: "malformed header gives a new trace", traceparent: "not-a-traceparent"},
		{name: "all-zero trace id gives a new trace", traceparent: "00-00000000000000000000000000000000-00f067aa0ba902b7-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", nil) // a made-up request, as a program would receive it
			if tt.traceparent != "" {
				r.Header.Set("traceparent", tt.traceparent)
			}

			got := trace.SpanContextFromContext(withTrace(r)).TraceID()

			if !got.IsValid() {
				t.Fatalf("got trace id %q, want a valid one", got)
			}
			if same := got.String() == incoming; same != tt.wantSame {
				t.Errorf("got trace id %s, want the header's (%s): %v", got, incoming, tt.wantSame)
			}
		})
	}
}

// Two requests without a header must get different trace ids, or their lines would be mixed up.
func TestNewTracesDiffer(t *testing.T) {
	a := trace.SpanContextFromContext(withTrace(httptest.NewRequest("POST", "/", nil))).TraceID()
	b := trace.SpanContextFromContext(withTrace(httptest.NewRequest("POST", "/", nil))).TraceID()
	if a == b {
		t.Errorf("got the same trace id %s twice, want two different ones", a)
	}
}
