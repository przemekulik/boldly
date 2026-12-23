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

	"github.com/przemekulik/boldly/engine/internal/inventory"
	"github.com/przemekulik/boldly/internal/health"
	"github.com/przemekulik/boldly/internal/telemetry"
)

// main is where the program starts: it reads the settings, makes the logger, then hands over to run until a stop
// signal arrives. It exits with code 1 if the settings are wrong or run fails.
func main() {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "engine not started, these settings are wrong:")
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// "engine healthcheck": Docker starts this second copy to ask the running engine whether it is ready
	// (ADR 0015 rule 3). It asks over 127.0.0.1, inside the same container, then exits without starting anything:
	// 0 for ready, 1 otherwise, with the reason on stderr (Docker keeps it, see docker inspect).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := health.Ask("http://" + net.JoinHostPort("127.0.0.1", cfg.port) + "/readyz"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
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
		return fmt.Errorf("database config: %w", err) // %w puts err inside the new error, so callers can still find it
	}
	defer pool.Close() // defer: runs when run returns, after the server and the loop have stopped (shutdown step 4)
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("database unreachable: %w", err) // fail at start, not on the first request
	}

	// shortcut: HTTP/1.1 only, enough for Connect+JSON; unencrypted HTTP/2 when a gRPC client arrives (phase 7, #8).
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.host, cfg.port),
		Handler:           newHandler(pool, cfg.holdTTL, logger),
		ReadHeaderTimeout: 5 * time.Second,  // drop clients that never finish sending headers
		ReadTimeout:       15 * time.Second, // or the whole request, body included
		// How long a connection may wait for its next request. Without it, ReadTimeout would count here too and close
		// connections that clients want to use again; Go's HTTP client keeps them for 90 seconds.
		IdleTimeout: 2 * time.Minute,
	}

	// Open the port first, so "engine listening" is only logged once it is true; a taken port fails here.
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("open port: %w", err)
	}
	appLogger.Info("engine listening", "addr", listener.Addr().String())

	// The server runs in the background (a goroutine), so that run can wait for "stop" at the same time.
	// If serving fails, its error arrives through serverErr.
	// A channel is a pipe between goroutines: one puts a value in (<-), another takes it out. It has room for one
	// value, so the goroutine can always put its error in and finish, even if nobody takes it out.
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }() // go: run this function in the background

	// The hold-expiry loop (ADR 0012 rule 2) runs in the background too, next to the server.
	loopCtx, stopLoop := context.WithCancel(ctx) // flips when ctx does, or when stopLoop is called
	loopDone := make(chan struct{})              // carries no values; it is closed when the loop has returned
	go func() {
		defer close(loopDone)
		inventory.RunHoldExpiry(loopCtx, pool, cfg.holdExpiryInterval, appLogger)
	}()
	// Shutdown step 3: wait for the loop, which may still be releasing a hold. Deferred, so it happens however run
	// returns, and before pool.Close, because the last defer runs first. stopLoop is for when the server failed: ctx
	// hasn't flipped then, and the loop would run on.
	defer func() {
		stopLoop()
		<-loopDone // taking from a closed channel doesn't wait, so this waits exactly until the loop has returned
	}()

	// select waits until one of its cases can go ahead: the server failed, or ctx flipped to "stop".
	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// Shutdown steps 1 and 2: accept no new requests, and let requests in progress finish (at most 10 s).
	appLogger.Info("engine shutting down")
	// A new ctx that flips by itself after 10 seconds. It starts from context.Background() (a fresh, empty ctx),
	// because ctx has already flipped to "stop".
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel() // defer: run this when run returns; cancel frees the timer
	return srv.Shutdown(shutdownCtx)
}
