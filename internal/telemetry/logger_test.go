// Unit tests for the logger (logger.go). No database needed, so they also run in task test-quick.

package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

// One call gives one JSON line with the fields ADR 0007 requires.
func TestLoggerWritesJSONLines(t *testing.T) {
	var buf bytes.Buffer // the logger writes here instead of stdout
	logger := NewLogger(&buf, slog.LevelInfo)
	logger.Info("program started", "port", "8080")

	var got map[string]any // any JSON object
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("line is not JSON: %v\n%s", err, buf.String())
	}
	for key, want := range map[string]string{"level": "INFO", "msg": "program started", "port": "8080"} {
		if got[key] != want {
			t.Errorf("got %s %v, want %q", key, got[key], want)
		}
	}
	if stamp, _ := got["time"].(string); !strings.HasSuffix(stamp, "Z") {
		t.Errorf("got time %q, want UTC (ending in Z)", stamp)
	}
}

// The level decides which lines are written. (Turning the setting's text into a level, and refusing
// made-up ones, is tested in config_test.go.)
func TestLoggerLevel(t *testing.T) {
	tests := []struct {
		name      string
		level     slog.Level // the lowest level written
		wantDebug bool       // a DEBUG line is written
		wantInfo  bool       // an INFO line is written
	}{
		{name: "info skips debug lines", level: slog.LevelInfo, wantInfo: true},
		{name: "debug writes debug lines", level: slog.LevelDebug, wantDebug: true, wantInfo: true},
		{name: "warn skips info lines", level: slog.LevelWarn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := NewLogger(&buf, tt.level)
			logger.Debug("a debug line")
			logger.Info("an info line")
			if got := strings.Contains(buf.String(), "a debug line"); got != tt.wantDebug {
				t.Errorf("got debug line written %v, want %v", got, tt.wantDebug)
			}
			if got := strings.Contains(buf.String(), "an info line"); got != tt.wantInfo {
				t.Errorf("got info line written %v, want %v", got, tt.wantInfo)
			}
		})
	}
}

// A line written with a request's ctx gets that request's trace_id, also from a logger made with With (as programs
// do, see the trap in traceHandler's WithAttrs); a line without a trace gets no trace_id.
func TestLoggerAddsTraceID(t *testing.T) {
	ctx := withTrace(httptest.NewRequest("POST", "/", nil)) // a request's ctx, with a new trace (trace.go)
	want := trace.SpanContextFromContext(ctx).TraceID().String()
	tests := []struct {
		name        string
		ctx         context.Context
		withKind    bool   // the logger is made with With("kind", "app"), as programs do
		wantTraceID string // empty means: no trace_id field at all
	}{
		{name: "line with a trace gets its trace_id", ctx: ctx, wantTraceID: want},
		{name: "logger made with With still adds trace_id", ctx: ctx, withKind: true, wantTraceID: want},
		{name: "line without a trace gets no trace_id", ctx: t.Context()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := NewLogger(&buf, slog.LevelInfo)
			if tt.withKind {
				logger = logger.With("kind", "app")
			}
			logger.InfoContext(tt.ctx, "a line")

			var got map[string]any
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
				t.Fatalf("line is not JSON: %v\n%s", err, buf.String())
			}
			traceID, has := got["trace_id"]
			if tt.wantTraceID == "" && has {
				t.Errorf("got trace_id %v, want none", traceID)
			}
			if tt.wantTraceID != "" && traceID != tt.wantTraceID {
				t.Errorf("got trace_id %v, want %s", traceID, tt.wantTraceID)
			}
		})
	}
}
