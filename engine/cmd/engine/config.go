// config and loadConfig: the engine's settings, read from environment variables in one place at start-up (ADR 0008).

package main

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/przemekulik/boldly/engine/internal/inventory"
)

// config holds the engine's settings, after loadConfig has filled in the defaults and checked every value.
type config struct {
	databaseURL string        // secret: it contains the database password, so it is never printed or logged
	host        string        // the IP address it listens on: 127.0.0.1 (this computer only) or 0.0.0.0 (every connection)
	port        string        // the port the engine listens on, e.g. "8080"
	logLevel    slog.Level    // the lowest log level written
	holdTTL     time.Duration // how long a new hold lasts before it expires (ADR 0012)

	// How often the engine looks for expired holds. Not a setting: always inventory.HoldExpiryInterval, and only here
	// so that tests can use a shorter one.
	holdExpiryInterval time.Duration
}

// loadConfig reads the engine's settings from environment variables (all listed in
// docs/reference/configuration.md), fills in the defaults and checks every value. If any value is wrong, it returns
// all the problems together, one per line, so they can all be fixed at once.
func loadConfig() (config, error) {
	cfg := config{holdExpiryInterval: inventory.HoldExpiryInterval}
	var problems []error // every problem found; empty means all settings are fine

	cfg.databaseURL = os.Getenv("BOLDLY_ENGINE_DATABASE_URL")
	if cfg.databaseURL == "" {
		problems = append(problems, errors.New("BOLDLY_ENGINE_DATABASE_URL is not set (task engine:run sets it for the local stack)"))
	}

	// Only this computer by default; containers set 0.0.0.0, so other containers can reach the engine.
	cfg.host = cmp.Or(os.Getenv("BOLDLY_ENGINE_HOST"), "127.0.0.1")
	if net.ParseIP(cfg.host) == nil {
		problems = append(problems, fmt.Errorf("BOLDLY_ENGINE_HOST %q is not an IP address (e.g. 127.0.0.1, or 0.0.0.0 for every connection)", cfg.host))
	}

	cfg.port = cmp.Or(os.Getenv("BOLDLY_ENGINE_PORT"), "8080") // cmp.Or: the first value that is not empty
	port, err := strconv.Atoi(cfg.port)
	if err != nil {
		problems = append(problems, fmt.Errorf("BOLDLY_ENGINE_PORT %q is not a valid port number", cfg.port))
	} else if port < 1 || port > 65535 {
		problems = append(problems, fmt.Errorf("BOLDLY_ENGINE_PORT %q is not in the valid range 1-65535", cfg.port))
	}

	// An empty setting keeps the default: the zero value of slog.Level is info.
	if level := os.Getenv("BOLDLY_ENGINE_LOG_LEVEL"); level != "" {
		if err := cfg.logLevel.UnmarshalText([]byte(level)); err != nil {
			problems = append(problems, fmt.Errorf("BOLDLY_ENGINE_LOG_LEVEL %q is not a log level (debug, info, warn or error)", level))
		}
	}

	// A Go duration, e.g. "15m", "90s" or "1h30m". Short ones are for demos that show a hold expiring.
	cfg.holdTTL = 15 * time.Minute
	if ttl := os.Getenv("BOLDLY_ENGINE_HOLD_TTL"); ttl != "" {
		d, err := time.ParseDuration(ttl)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf("BOLDLY_ENGINE_HOLD_TTL %q is not a duration (e.g. 15m, 90s, 1h30m)", ttl))
		case d <= 0:
			problems = append(problems, fmt.Errorf("BOLDLY_ENGINE_HOLD_TTL %q is not longer than 0", ttl))
		default:
			cfg.holdTTL = d
		}
	}

	// errors.Join turns the list into one error that prints one problem per line; for an empty list it gives nil.
	return cfg, errors.Join(problems...)
}
