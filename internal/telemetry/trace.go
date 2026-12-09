// withTrace: gives each request a trace id, following the W3C Trace Context standard (ADR 0007).

package telemetry

import (
	"context"
	"crypto/rand"
	"net/http"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// withTrace returns the request's ctx with a trace attached: the one from the request's traceparent header if
// there is a valid one, otherwise a new one. Code that handles the request finds the trace id in ctx with
// trace.SpanContextFromContext(ctx).TraceID().
//
// shortcut: we only read and create trace ids; from phase 5 OpenTelemetry does this (and records spans) itself (#9).
func withTrace(r *http.Request) context.Context {
	// Look for a traceparent header. If it is missing or malformed, Extract returns ctx unchanged.
	ctx := propagation.TraceContext{}.Extract(r.Context(), propagation.HeaderCarrier(r.Header))

	if !trace.SpanContextFromContext(ctx).IsValid() {
		return newTrace(ctx)
	}
	return ctx
}

// newTrace returns ctx with a new trace attached, with random ids as the standard requires.
func newTrace(ctx context.Context) context.Context {
	var traceID trace.TraceID // 16 bytes, written as 32 hexadecimal characters
	var spanID trace.SpanID   // 8 bytes; the standard requires one, even though we don't record spans yet
	rand.Read(traceID[:])     // crypto/rand: fills the bytes with random values (it never fails)
	rand.Read(spanID[:])
	// Attach both ids to ctx; withTrace and traceHandler read them back from there.
	return trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID,
		SpanID:  spanID,
	}))
}
