// Unit tests for passing a trace on to called programs (trace_transport.go). No network needed.

package telemetry

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

// recordHeader is a fake transport that keeps the traceparent header it was asked to send.
type recordHeader struct{ got *string }

func (rec recordHeader) RoundTrip(r *http.Request) (*http.Response, error) {
	*rec.got = r.Header.Get("traceparent")
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: r}, nil
}

// A request sent with a trace in its ctx carries that trace; one without carries no traceparent header.
func TestTraceTransport(t *testing.T) {
	traced := withTrace(httptest.NewRequest("GET", "/", nil)) // an incoming request's ctx, with a trace
	want := trace.SpanContextFromContext(traced).TraceID().String()
	tests := []struct {
		name        string
		wantTraceID string // empty means: the request has no trace, and must get no traceparent header
	}{
		{name: "request with a trace passes it on", wantTraceID: want},
		{name: "request without a trace sends no header"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if tt.wantTraceID != "" {
				ctx = traced
			}
			var got string
			client := &http.Client{Transport: NewTraceTransport(recordHeader{&got})}
			req, _ := http.NewRequestWithContext(ctx, "GET", "http://engine.example/", nil)
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()

			if tt.wantTraceID == "" && got != "" {
				t.Errorf("got traceparent %q, want none", got)
			}
			if tt.wantTraceID != "" && (len(got) != 55 || got[3:35] != tt.wantTraceID) {
				t.Errorf("got traceparent %q, want one with trace id %s", got, tt.wantTraceID)
			}
		})
	}
}
