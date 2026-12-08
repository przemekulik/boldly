// main and run: starting and stopping the engine.

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/internal/telemetry"
)

func main() {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "engine not started, these settings are wrong:")
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// The engine's logger (ADR 0007). It has no "kind" yet: each part of the engine adds its own.
	logger := telemetry.NewLogger(os.Stdout, cfg.logLevel)
	appLogger := logger.With("kind", "app") // for main's own lines
	appLogger.Info("engine settings", "host", cfg.host, "port", cfg.port, "log_level", cfg.logLevel)

	// ctx is a "stop" switch: it flips when a stop signal arrives,
	// either Ctrl+C (SIGINT) or a container being stopped (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg, logger)
	stop() // called directly, not with defer: os.Exit below would skip a deferred call
	if err != nil {
		appLogger.Error("engine stopped with an error", "error", err)
		os.Exit(1)
	}
}

// run starts the engine with the settings in cfg (already checked by loadConfig) and keeps it running until
// ctx flips to "stop". Then it shuts down cleanly and returns. Tests call it directly, each with settings and a
// logger of its choice. The logger has no "kind" yet: run and newHandler add it.
func run(ctx context.Context, cfg config, logger *slog.Logger) error {
	appLogger := logger.With("kind", "app") // for run's own lines
	// A pool keeps a few connections open and lends them to requests, instead of connecting per request.
	pool, err := pgxpool.New(ctx, cfg.databaseURL)
	if err != nil {
		return fmt.Errorf("database config: %w", err)
	}
	defer pool.Close() // shutdown step 3: runs when run returns, after the server has stopped
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("database unreachable: %w", err) // fail at start, not on the first request
	}

	// shortcut: HTTP/1.1 only, enough for Connect+JSON; enable unencrypted HTTP/2 when a gRPC client arrives (phase 7).
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.host, cfg.port),
		Handler:           newHandler(pool, logger),
		ReadHeaderTimeout: 5 * time.Second, // drop clients that never finish sending headers
	}

	// Open the port first, so "engine listening" is only logged once it is true; a taken port fails here.
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("open port: %w", err)
	}
	appLogger.Info("engine listening", "addr", listener.Addr().String())

	// The server runs in the background (a goroutine), so that run can wait for "stop" at the same time.
	// If serving fails, its error arrives through serverErr.
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }()

	// Wait for whichever comes first.
	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// Shutdown steps 1 and 2: accept no new requests, and let requests in progress finish (at most 10 s).
	appLogger.Info("engine shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
