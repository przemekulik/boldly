// config and loadConfig: the REST adapter's settings, read from environment variables in one place at start-up
// (ADR 0008).

package main

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
)

// config holds the adapter's settings, after loadConfig has filled in the defaults and checked every value.
type config struct {
	host      string     // the address the adapter listens on: 127.0.0.1 (this computer only) or 0.0.0.0 (every connection)
	port      string     // the port the adapter listens on, e.g. "8081"
	engineURL string     // where the engine answers, e.g. "http://localhost:8080"
	logLevel  slog.Level // the lowest log level written
}

// loadConfig reads the adapter's settings from environment variables (all listed in the README "Configuration"
// table), fills in the defaults and checks every value. If any value is wrong, it returns all the problems
// together, one per line, so they can all be fixed at once.
//
// shortcut: the host, port and log level checks are copies of the engine's (engine/cmd/engine/config.go); move them into
// internal/ when a third Go program needs them (realtime, phase 8).
func loadConfig() (config, error) {
	var cfg config
	var problems []error // every problem found; empty means all settings are fine

	// Only this computer by default; containers set 0.0.0.0, so other containers can reach the adapter.
	cfg.host = cmp.Or(os.Getenv("BOLDLY_REST_HOST"), "127.0.0.1")
	if net.ParseIP(cfg.host) == nil {
		problems = append(problems, fmt.Errorf("BOLDLY_REST_HOST %q is not an IP address (e.g. 127.0.0.1, or 0.0.0.0 for every connection)", cfg.host))
	}

	cfg.port = cmp.Or(os.Getenv("BOLDLY_REST_PORT"), "8081") // cmp.Or: the first value that is not empty
	port, err := strconv.Atoi(cfg.port)
	if err != nil {
		problems = append(problems, fmt.Errorf("BOLDLY_REST_PORT %q is not a valid port number", cfg.port))
	} else if port < 1 || port > 65535 {
		problems = append(problems, fmt.Errorf("BOLDLY_REST_PORT %q is not in the valid range 1-65535", cfg.port))
	}

	cfg.engineURL = cmp.Or(os.Getenv("BOLDLY_REST_ENGINE_URL"), "http://localhost:8080")

	engineURL, err := url.Parse(cfg.engineURL)
	// url.Parse accepts almost any text, so check the parts ourselves: an http or https scheme, then a host.
	if err != nil || (engineURL.Scheme != "http" && engineURL.Scheme != "https") {
		problems = append(problems, fmt.Errorf("BOLDLY_REST_ENGINE_URL %q is not a valid URL (must start with http:// or https://)", cfg.engineURL))
	} else if engineURL.Host == "" {
		problems = append(problems, fmt.Errorf("BOLDLY_REST_ENGINE_URL %q is not a valid URL (must have a host)", cfg.engineURL))
	}

	// An empty setting keeps the default: the zero value of slog.Level is info.
	if level := os.Getenv("BOLDLY_REST_LOG_LEVEL"); level != "" {
		if err := cfg.logLevel.UnmarshalText([]byte(level)); err != nil {
			problems = append(problems, fmt.Errorf("BOLDLY_REST_LOG_LEVEL %q is not a log level (debug, info, warn or error)", level))
		}
	}

	// errors.Join turns the list into one error that prints one problem per line; for an empty list it gives nil.
	return cfg, errors.Join(problems...)
}
