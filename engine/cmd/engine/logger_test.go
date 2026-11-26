// Unit tests for the engine's logger (logger.go). No database needed, so they also run in task test-quick.

package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// One call gives one JSON line with the fields ADR 0007 requires.
func TestLoggerWritesJSONLines(t *testing.T) {
	var buf bytes.Buffer // the logger writes here instead of stdout
	logger := newLogger(&buf, slog.LevelInfo)
	logger.Info("engine started", "port", "8080")

	var got map[string]any // any JSON object
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("line is not JSON: %v\n%s", err, buf.String())
	}
	for key, want := range map[string]string{"level": "INFO", "msg": "engine started", "port": "8080"} {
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
			logger := newLogger(&buf, tt.level)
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
