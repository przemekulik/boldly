// Unit tests for the access line (access_log.go). No database needed, so they also run in task test-quick:
// instead of the real router, the middleware wraps a small fake handler.

package telemetry

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve sends r through WithAccessLog wrapped around next, with a logger that writes to memory, and returns
// the log lines written, each as a JSON object, plus the raw text.
func serve(t *testing.T, next http.Handler, r *http.Request) ([]map[string]any, string) {
	t.Helper()
	var buf bytes.Buffer
	WithAccessLog(next, NewLogger(&buf, slog.LevelInfo)).ServeHTTP(httptest.NewRecorder(), r)

	var lines []map[string]any
	for _, text := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var line map[string]any
		if err := json.Unmarshal([]byte(text), &line); err != nil {
			t.Fatalf("line is not JSON: %v\n%s", err, text)
		}
		lines = append(lines, line)
	}
	return lines, buf.String()
}

// respondWith is a fake handler that answers every request with the given status.
func respondWith(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	})
}

// One request gives one access line with the fields agreed in step 5d (OpenTelemetry names, ADR 0007).
func TestAccessLine(t *testing.T) {
	lines, _ := serve(t, respondWith(http.StatusOK), httptest.NewRequest("POST", "/boldly.catalog.v1.CatalogService/GetVoyage", nil))

	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}
	got := lines[0]
	for key, want := range map[string]any{
		"level":                     "INFO",
		"kind":                      "access",
		"msg":                       "request finished",
		"http.request.method":       "POST",
		"url.path":                  "/boldly.catalog.v1.CatalogService/GetVoyage",
		"http.response.status_code": float64(200), // JSON numbers are read back as float64
	} {
		if got[key] != want {
			t.Errorf("got %s %v, want %v", key, got[key], want)
		}
	}
	if _, ok := got["duration_ms"].(float64); !ok {
		t.Errorf("got duration_ms %v, want a number", got["duration_ms"])
	}
	if id, _ := got["trace_id"].(string); len(id) != 32 {
		t.Errorf("got trace_id %q, want 32 hexadecimal characters", id)
	}
}

// The line shows the status the code behind the middleware answered with.
func TestAccessLineStatus(t *testing.T) {
	tests := []struct {
		name string
		next http.Handler
		want float64
	}{
		{name: "ok gives 200", next: respondWith(http.StatusOK), want: 200},
		{name: "not found gives 404", next: respondWith(http.StatusNotFound), want: 404},
		{name: "our fault gives 500", next: respondWith(http.StatusInternalServerError), want: 500},
		{name: "body without a status gives 200, Go's default", want: 200,
			next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, _ := serve(t, tt.next, httptest.NewRequest("POST", "/", nil))
			if got := lines[0]["http.response.status_code"]; got != tt.want {
				t.Errorf("got status %v, want %v", got, tt.want)
			}
		})
	}
}

// A request that arrives with a valid traceparent header keeps that trace id.
func TestAccessLineFollowsClientTrace(t *testing.T) {
	const incoming = "4bf92f3577b34da6a3ce929d0e0e4736"
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("traceparent", "00-"+incoming+"-00f067aa0ba902b7-01")

	lines, _ := serve(t, respondWith(http.StatusOK), r)

	if got := lines[0]["trace_id"]; got != incoming {
		t.Errorf("got trace_id %v, want %s", got, incoming)
	}
}

// An error line written by the code behind the middleware (as logAndHide does) has the same trace_id as the
// access line. This proves the request's ctx, with its trace, reaches that code.
func TestErrorAndAccessLinesShareTrace(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf, slog.LevelInfo)
	failing := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.ErrorContext(r.Context(), "request failed")
		w.WriteHeader(http.StatusInternalServerError)
	})
	WithAccessLog(failing, logger).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil))

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2 (error, then access):\n%s", len(lines), buf.String())
	}
	var errorLine, accessLine map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &errorLine); err != nil {
		t.Fatalf("error line is not JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &accessLine); err != nil {
		t.Fatalf("access line is not JSON: %v", err)
	}
	if errorLine["trace_id"] == nil || errorLine["trace_id"] != accessLine["trace_id"] {
		t.Errorf("got trace_id %v on the error line and %v on the access line, want the same",
			errorLine["trace_id"], accessLine["trace_id"])
	}
}

// A login token never appears in the log, whether it is sent in a header or in the address (ADR 0007).
func TestAccessLineHidesSecrets(t *testing.T) {
	const token = "secret-token-4711"
	r := httptest.NewRequest("POST", "/?access_token="+token, nil)
	r.Header.Set("Authorization", "Bearer "+token)

	_, text := serve(t, respondWith(http.StatusOK), r)

	if strings.Contains(text, token) {
		t.Errorf("the token appears in the log:\n%s", text)
	}
}
