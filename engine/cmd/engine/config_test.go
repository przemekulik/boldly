// Unit tests for the engine's settings (config.go). No Docker needed, so they also run in task test-quick.

package main

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/przemekulik/boldly/engine/internal/inventory"
)

// loadConfig fills in defaults, accepts good values, and reports every wrong value.
func TestLoadConfig(t *testing.T) {
	const url = "postgres://boldly:secret@localhost:5432/boldly" // a made-up address, only for these tests
	tests := []struct {
		name     string
		url      string   // BOLDLY_ENGINE_DATABASE_URL
		host     string   // BOLDLY_ENGINE_HOST
		port     string   // BOLDLY_ENGINE_PORT
		level    string   // BOLDLY_ENGINE_LOG_LEVEL
		ttl      string   // BOLDLY_ENGINE_HOLD_TTL
		want     config   // the settings we expect, when there is no problem
		wantErrs []string // texts the error must contain; empty means "no error"
	}{
		{name: "only the database address set gives the defaults", url: url,
			want: config{host: "127.0.0.1", databaseURL: url, port: "8080", logLevel: slog.LevelInfo, holdTTL: 15 * time.Minute}},
		{name: "all set gives those values", url: url, host: "0.0.0.0", port: "9090", level: "debug", ttl: "90s",
			want: config{host: "0.0.0.0", databaseURL: url, port: "9090", logLevel: slog.LevelDebug, holdTTL: 90 * time.Second}},
		{name: "upper case log level is accepted", url: url, level: "WARN",
			want: config{host: "127.0.0.1", databaseURL: url, port: "8080", logLevel: slog.LevelWarn, holdTTL: 15 * time.Minute}},
		{name: "missing database address is refused",
			wantErrs: []string{"BOLDLY_ENGINE_DATABASE_URL is not set"}},
		{name: "host that is not an IP address is refused", url: url, host: "localhost",
			wantErrs: []string{`BOLDLY_ENGINE_HOST "localhost" is not an IP address`}},
		{name: "port that is not a number is refused", url: url, port: "abc",
			wantErrs: []string{`BOLDLY_ENGINE_PORT "abc" is not a valid port number`}},
		{name: "port 0 is refused", url: url, port: "0",
			wantErrs: []string{`BOLDLY_ENGINE_PORT "0" is not in the valid range 1-65535`}},
		{name: "port above 65535 is refused", url: url, port: "65536",
			wantErrs: []string{`BOLDLY_ENGINE_PORT "65536" is not in the valid range 1-65535`}},
		{name: "made up log level is refused", url: url, level: "loud",
			wantErrs: []string{`BOLDLY_ENGINE_LOG_LEVEL "loud" is not a log level`}},
		{name: "hold TTL that is not a duration is refused", url: url, ttl: "15",
			wantErrs: []string{`BOLDLY_ENGINE_HOLD_TTL "15" is not a duration`}},
		{name: "hold TTL of 0 is refused", url: url, ttl: "0s",
			wantErrs: []string{`BOLDLY_ENGINE_HOLD_TTL "0s" is not longer than 0`}},
		{name: "negative hold TTL is refused", url: url, ttl: "-5m",
			wantErrs: []string{`BOLDLY_ENGINE_HOLD_TTL "-5m" is not longer than 0`}},
		{name: "several wrong values are all reported", port: "abc", level: "loud",
			wantErrs: []string{"BOLDLY_ENGINE_DATABASE_URL is not set", `BOLDLY_ENGINE_PORT "abc"`, `BOLDLY_ENGINE_LOG_LEVEL "loud"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv sets a setting for this test only; an empty value counts as "not set".
			t.Setenv("BOLDLY_ENGINE_DATABASE_URL", tt.url)
			t.Setenv("BOLDLY_ENGINE_HOST", tt.host)
			t.Setenv("BOLDLY_ENGINE_PORT", tt.port)
			t.Setenv("BOLDLY_ENGINE_LOG_LEVEL", tt.level)
			t.Setenv("BOLDLY_ENGINE_HOLD_TTL", tt.ttl)

			got, err := loadConfig()

			if len(tt.wantErrs) == 0 { // this row expects no problem
				if err != nil {
					t.Fatalf("got error %v, want none", err)
				}
				tt.want.holdExpiryInterval = inventory.HoldExpiryInterval // the same in every row: not a setting
				if got != tt.want {
					t.Errorf("got %+v, want %+v", got, tt.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("got no error, want one containing %q", tt.wantErrs)
			}
			for _, want := range tt.wantErrs {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("got error:\n%v\nwant it to contain %q", err, want)
				}
			}
		})
	}
}
