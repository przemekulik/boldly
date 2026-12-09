// NewTraceTransport: passes a request's trace on to the programs it calls, following W3C Trace Context (ADR 0007).

package telemetry

import (
	"net/http"

	"go.opentelemetry.io/otel/propagation"
)

// NewTraceTransport wraps next (what an http.Client uses to send requests), so that every outgoing request whose
// ctx carries a trace (withTrace) gets a traceparent header. The called program then follows that trace instead
// of starting a new one, so all programs' lines for one request share one trace_id.
//
// shortcut: our own stop-gap, like withTrace; from phase 5, OpenTelemetry's HTTP transport does this (and records
// spans) itself (#9).
func NewTraceTransport(next http.RoundTripper) http.RoundTripper {
	return traceTransport{next}
}

// traceTransport is NewTraceTransport's result. RoundTrip is the one method an http.RoundTripper must have: the
// http.Client calls it once for every request it sends.
type traceTransport struct{ next http.RoundTripper }

// RoundTrip adds the traceparent header, then sends the request with next.
func (t traceTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context()) // a RoundTripper must not change the request it was given, so it changes a copy
	propagation.TraceContext{}.Inject(r.Context(), propagation.HeaderCarrier(r.Header))
	return t.next.RoundTrip(r)
}
