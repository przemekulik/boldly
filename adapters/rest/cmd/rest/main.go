// main and run: starting and stopping the REST adapter.

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/gen/go/boldly/booking/v1/bookingv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/inventory/v1/inventoryv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/pricing/v1/pricingv1connect"
	"github.com/przemekulik/boldly/internal/health"
	"github.com/przemekulik/boldly/internal/telemetry"
)

// main is where the program starts: it reads the settings, makes the logger, then hands over to run until a stop
// signal arrives. It exits with code 1 if the settings are wrong or run fails.
func main() {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "rest adapter not started, these settings are wrong:")
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// "rest healthcheck": Docker starts this second copy to ask the running adapter whether it is ready
	// (ADR 0015 rule 3). It asks over 127.0.0.1, inside the same container, then exits without starting anything:
	// 0 for ready, 1 otherwise, with the reason on stderr (Docker keeps it, see docker inspect).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := health.Ask("http://" + net.JoinHostPort("127.0.0.1", cfg.port) + "/readyz"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// The adapter's logger (ADR 0007). It has no "kind" yet: each part of the adapter adds its own.
	logger := telemetry.NewLogger(os.Stdout, cfg.logLevel)
	appLogger := logger.With("kind", "app") // for main's own lines
	appLogger.Info("rest adapter settings", "host", cfg.host, "port", cfg.port, "engine_url", redacted(cfg.engineURL), "log_level", cfg.logLevel)

	// ctx is a "stop" switch: it flips when a stop signal arrives,
	// either Ctrl+C (SIGINT) or a container being stopped (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg, logger)
	stop() // called directly, not with defer: os.Exit below would skip a deferred call
	if err != nil {
		appLogger.Error("rest adapter stopped with an error", "error", err)
		os.Exit(1)
	}
}

// run starts the adapter with the settings in cfg (already checked by loadConfig) and keeps it running until ctx
// flips to "stop". Then it shuts down cleanly and returns. Tests call it directly, each with settings and a logger
// of its choice. The logger has no "kind" yet: run and newHandler add it.
func run(ctx context.Context, cfg config, logger *slog.Logger) error {
	appLogger := logger.With("kind", "app") // for run's own lines

	// The engine's clients, one per service, sharing one HTTP client: they send each call to the engine over the
	// network, passing the request's trace on, and the caller headers (callerHeaders in caller_headers.go).
	httpClient := &http.Client{
		Transport: telemetry.NewTraceTransport(http.DefaultTransport),
		Timeout:   10 * time.Second, // a call the engine doesn't answer in time fails, instead of waiting forever
	}
	withCallerHeaders := connect.WithInterceptors(callerHeaders())
	engine := engineClients{
		bookingv1connect.NewBookingServiceClient(httpClient, cfg.engineURL, withCallerHeaders),
		catalogv1connect.NewCatalogServiceClient(httpClient, cfg.engineURL, withCallerHeaders),
		inventoryv1connect.NewInventoryServiceClient(httpClient, cfg.engineURL, withCallerHeaders),
		pricingv1connect.NewPricingServiceClient(httpClient, cfg.engineURL, withCallerHeaders),
	}

	// HTTP/1.1 only, on purpose: it is all REST clients need. (gRPC needs HTTP/2, but gRPC clients call the engine,
	// not this adapter; see the engine's main.go.)
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.host, cfg.port),
		Handler:           newHandler(logger, engine),
		ReadHeaderTimeout: 5 * time.Second,  // drop clients that never finish sending headers
		ReadTimeout:       15 * time.Second, // or the whole request, body included
		// How long a connection may wait for its next request. Without it, ReadTimeout would count here too and close
		// connections that clients want to use again; Go's HTTP client keeps them for 90 seconds.
		IdleTimeout: 2 * time.Minute,
	}

	// Open the port first, so "rest adapter listening" is only logged once it is true; a taken port fails here.
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("open port: %w", err)
	}
	appLogger.Info("rest adapter listening", "addr", listener.Addr().String())

	// The server runs in the background (a goroutine), so that run can wait for "stop" at the same time.
	// If serving fails, its error arrives through serverErr.
	// A channel is a pipe between goroutines: one puts a value in (<-), another takes it out. It has room for one
	// value, so the goroutine can always put its error in and finish, even if nobody takes it out.
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }() // go: run this function in the background

	// select waits until one of its cases can go ahead: the server failed, or ctx flipped to "stop".
	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	// Shutdown: accept no new requests, and let requests in progress finish (at most 10 s).
	appLogger.Info("rest adapter shutting down")
	// A new ctx that flips by itself after 10 seconds. It starts from context.Background() (a fresh, empty ctx),
	// because ctx has already flipped to "stop".
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel() // defer: run this when run returns; cancel frees the timer
	return srv.Shutdown(shutdownCtx)
}

// redacted is the URL with any password in it replaced by "xxxxx", so it can be logged: settings can carry one
// (http://user:password@host). loadConfig has already checked that the URL can be read.
func redacted(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "(not a URL)"
	}
	return u.Redacted()
}
