// NewLogger: the logger every Boldly Go program uses, which writes JSON lines (ADR 0007).

package telemetry

import (
	"context"
	"io"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// NewLogger returns a logger that writes one JSON object per line to w (stdout in a program, memory in tests) and
// skips lines below level. The level comes from the program's settings, which have already checked it.
//
// Lines written with a request's ctx (InfoContext, ErrorContext, …) also get its trace_id (see traceHandler).
//
// It adds no kind field: whoever uses it adds their own (app, access or security),
// because a field added twice would appear twice in the line.
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	// Read from the inside out: the JSON handler writes each line; traceHandler, in front of it, first adds
	// trace_id; slog.New turns the pair into a logger with Info, Error, With and so on.
	return slog.New(traceHandler{slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: utcTime,
	})})
}

// --- Helpers ---

// traceHandler sits in front of the JSON handler: for every line whose ctx carries a trace (trace.go), it adds the
// field trace_id, then passes the line on. The JSON handler is embedded (listed without a field name), so
// traceHandler gets all its methods; it replaces only Handle, WithAttrs and WithGroup.
//
// shortcut: our own stop-gap; from phase 5, OpenTelemetry's slog bridge adds trace_id instead (#9).
type traceHandler struct{ slog.Handler }

// Handle is called once for every line written, with the ctx the line was written with.
func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()))
	}

	return h.Handler.Handle(ctx, r)
}

// WithAttrs is called by logger.With(…), e.g. With("kind", "app"). The JSON handler builds the new handler; we
// put a traceHandler in front of it again, or every logger made with With would lose trace_id.
func (h traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(attrs)}
}

// WithGroup is called by logger.WithGroup(…); for the same reason as WithAttrs, it keeps traceHandler in front.
func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(name)}
}

// utcTime writes every line's time in UTC (ADR 0007), whatever the machine's time zone.
// slog calls it for each field of each line, just before writing it.
func utcTime(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey && len(groups) == 0 {
		a.Value = slog.TimeValue(a.Value.Time().UTC())
	}
	return a
}
