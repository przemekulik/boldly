// WithAccessLog: the middleware that writes one access line per request (ADR 0007).

package telemetry

import (
	"log/slog"
	"net/http"

	"github.com/felixge/httpsnoop"
)

// WithAccessLog wraps next (the router), so that every request first gets a trace (withTrace) and, once next has
// answered, one access line with "kind":"access". The line uses OpenTelemetry's field names where they exist.
func WithAccessLog(next http.Handler, logger *slog.Logger) http.Handler {
	logger = logger.With("kind", "access") // every line from this logger gets "kind":"access"
	// http.HandlerFunc turns the function below into an http.Handler, the type a server and a router accept.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(withTrace(r))           // a copy of r whose ctx holds the trace
		m := httpsnoop.CaptureMetrics(next, w, r) // runs next; m.Code is the status, m.Duration the time it took

		// InfoContext with r's ctx, so the line gets trace_id (logger.go).
		logger.InfoContext(r.Context(), "request finished",
			"http.request.method", r.Method,
			"url.path", r.URL.Path, // the path only: the query string after "?" can hold secrets
			"http.response.status_code", m.Code,
			"duration_ms", float64(m.Duration.Microseconds())/1000, // milliseconds, with 3 decimals
		)
	})
}
