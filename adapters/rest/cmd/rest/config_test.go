// Unit tests for the REST adapter's settings (config.go). No engine needed, so they also run in task test-quick.

package main

import (
	"log/slog"
	"strings"
	"testing"
)

// loadConfig fills in defaults, accepts good values, and reports every wrong value.
func TestLoadConfig(t *testing.T) {
	const local = "http://localhost:8080" // the default engine address
	tests := []struct {
		name      string
		host      string   // BOLDLY_REST_HOST
		port      string   // BOLDLY_REST_PORT
		engineURL string   // BOLDLY_REST_ENGINE_URL
		level     string   // BOLDLY_REST_LOG_LEVEL
		want      config   // the settings we expect, when there is no problem
		wantErrs  []string // texts the error must contain; empty means "no error"
	}{
		{name: "nothing set gives the defaults",
			want: config{host: "127.0.0.1", port: "8081", engineURL: local, logLevel: slog.LevelInfo}},
		{name: "all set gives those values", host: "0.0.0.0", port: "9091", engineURL: "http://engine:8080", level: "debug",
			want: config{host: "0.0.0.0", port: "9091", engineURL: "http://engine:8080", logLevel: slog.LevelDebug}},
		{name: "https engine address is accepted", engineURL: "https://engine.example",
			want: config{host: "127.0.0.1", port: "8081", engineURL: "https://engine.example", logLevel: slog.LevelInfo}},
		{name: "engine address without http is refused", engineURL: "localhost:8080",
			wantErrs: []string{`BOLDLY_REST_ENGINE_URL "localhost:8080"`}},
		{name: "engine address with another scheme is refused", engineURL: "ftp://engine",
			wantErrs: []string{`BOLDLY_REST_ENGINE_URL "ftp://engine"`}},
		{name: "engine address without a host is refused", engineURL: "http://",
			wantErrs: []string{`BOLDLY_REST_ENGINE_URL "http://"`}},
		{name: "host that is not an IP address is refused", host: "localhost",
			wantErrs: []string{`BOLDLY_REST_HOST "localhost" is not an IP address`}},
		{name: "port that is not a number is refused", port: "abc",
			wantErrs: []string{`BOLDLY_REST_PORT "abc" is not a valid port number`}},
		{name: "port 0 is refused", port: "0",
			wantErrs: []string{`BOLDLY_REST_PORT "0" is not in the valid range 1-65535`}},
		{name: "made up log level is refused", level: "loud",
			wantErrs: []string{`BOLDLY_REST_LOG_LEVEL "loud" is not a log level`}},
		{name: "several wrong values are all reported", port: "abc", engineURL: "localhost:8080", level: "loud",
			wantErrs: []string{`BOLDLY_REST_PORT "abc"`, `BOLDLY_REST_ENGINE_URL "localhost:8080"`, `BOLDLY_REST_LOG_LEVEL "loud"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv sets a setting for this test only; an empty value counts as "not set".
			t.Setenv("BOLDLY_REST_HOST", tt.host)
			t.Setenv("BOLDLY_REST_PORT", tt.port)
			t.Setenv("BOLDLY_REST_ENGINE_URL", tt.engineURL)
			t.Setenv("BOLDLY_REST_LOG_LEVEL", tt.level)

			got, err := loadConfig()

			if len(tt.wantErrs) == 0 { // this row expects no problem
				if err != nil {
					t.Fatalf("got error %v, want none", err)
				}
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
