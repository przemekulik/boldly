// Unit tests for the engine's logger (logger.go). No database needed, so they also run in task test:quick.

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// One call gives one JSON line with the fields ADR 0007 requires.
func TestLoggerWritesJSONLines(t *testing.T) {
	var buf bytes.Buffer // the logger writes here instead of stdout
	logger, err := newLogger(&buf, "")
	if err != nil {
		t.Fatal(err)
	}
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
	if time, _ := got["time"].(string); !strings.HasSuffix(time, "Z") {
		t.Errorf("got time %q, want UTC (ending in Z)", time)
	}
}

// BOLDLY_ENGINE_LOG_LEVEL decides which lines are written.
func TestLoggerLevel(t *testing.T) {
	tests := []struct {
		name      string
		level     string // the BOLDLY_ENGINE_LOG_LEVEL setting
		wantErr   bool   // newLogger refuses the setting
		wantDebug bool   // a DEBUG line is written
		wantInfo  bool   // an INFO line is written
	}{
		{name: "empty level gives info", level: "", wantInfo: true},
		{name: "debug writes debug lines", level: "debug", wantDebug: true, wantInfo: true},
		{name: "upper case is accepted", level: "DEBUG", wantDebug: true, wantInfo: true},
		{name: "warn skips info lines", level: "warn"},
		{name: "made up level is refused", level: "loud", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger, err := newLogger(&buf, tt.level)
			if (err != nil) != tt.wantErr {
				t.Fatalf("got error %v, want error: %v", err, tt.wantErr)
			}
			if err != nil {
				return // refused, as wanted: there is no logger to check
			}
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
