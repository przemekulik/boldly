// main and run: starting and stopping the engine.

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	// ctx is a "stop" switch: it flips when a stop signal arrives,
	// either Ctrl+C (SIGINT) or a container being stopped (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The engine's logger (ADR 0007). If BOLDLY_ENGINE_LOG_LEVEL is wrong there is no logger yet, so that one message is plain text.
	logger, err := newLogger(os.Stdout, os.Getenv("BOLDLY_ENGINE_LOG_LEVEL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "BOLDLY_ENGINE_LOG_LEVEL:", err)
		os.Exit(1) // end the program with a "failed" status
	}
	logger = logger.With("kind", "app") // every line from here on gets "kind":"app"

	if err := run(ctx, logger); err != nil {
		logger.Error("engine stopped with an error", "error", err)
		os.Exit(1)
	}
}

// run starts the engine and keeps it running until ctx flips to "stop".
// Then it shuts down cleanly and returns. Tests call it directly, each with a logger of its choice.
func run(ctx context.Context, logger *slog.Logger) error {
	dbURL := os.Getenv("BOLDLY_ENGINE_DATABASE_URL")
	if dbURL == "" {
		return errors.New("BOLDLY_ENGINE_DATABASE_URL is not set (task engine sets it for the local stack)")
	}
	// A pool keeps a few connections open and lends them to requests, instead of connecting per request.
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("database config: %w", err)
	}
	defer pool.Close() // shutdown step 3: runs when run returns, after the server has stopped
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("database unreachable: %w", err) // fail at start, not on the first request
	}

	// shortcut: HTTP/1.1 only, enough for Connect+JSON; enable unencrypted HTTP/2 when a gRPC client arrives (phase 7).
	port := cmp.Or(os.Getenv("BOLDLY_ENGINE_PORT"), "8080") // first non-empty value wins
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newHandler(pool, logger),
		ReadHeaderTimeout: 5 * time.Second, // drop clients that never finish sending headers
	}

	// The server runs in the background (a goroutine), so that run can wait for "stop" at the same time.
	// If the server can't start (e.g. the port is taken), its error arrives through serverErr.
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("engine listening", "addr", srv.Addr)
		serverErr <- srv.ListenAndServe()
	}()

	// Wait for whichever comes first.
	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// Shutdown steps 1 and 2: accept no new requests, and let requests in progress finish (at most 10 s).
	logger.Info("engine shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
