// newHandler: the router, which decides which code answers which address; all but health calls go through the
// access log.

package main

import (
	"log/slog"
	"net/http"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/booking"
	"github.com/przemekulik/boldly/engine/internal/catalog"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/inventory"
	"github.com/przemekulik/boldly/engine/internal/pricing"
	"github.com/przemekulik/boldly/gen/go/boldly/booking/v1/bookingv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/inventory/v1/inventoryv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/pricing/v1/pricingv1connect"
	"github.com/przemekulik/boldly/internal/health"
	"github.com/przemekulik/boldly/internal/telemetry"
)

// maxRequestBytes is the largest request the engine reads: 1 MB, far more than any real call needs.
const maxRequestBytes = 1 << 20 // 1 shifted left by 20 bits: 1,048,576

// newHandler builds the router, which decides which code answers which address, and wraps it in the access log
// middleware; the health addresses sit in front of it, outside the access log. run uses it for the real server;
// main_test.go uses it for a test server. logger has no "kind" yet: each part adds its own.
func newHandler(pool *pgxpool.Pool, holdTTL time.Duration, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	// Connect keeps a whole request in memory; without a limit, one huge request could use it all up.
	limit := connect.WithReadMaxBytes(maxRequestBytes)
	// db.New: the Go functions sqlc generated from engine/queries/catalog.sql, using the pool's connections.
	catalogService := catalog.NewService(db.New(pool), logger) // the catalog adds its own "kind" (app, security)
	// The generated Connect code gives the catalog's address prefix (/boldly.catalog.v1.CatalogService/) and a
	// handler that calls catalogService's methods; mux.Handle adds both to the router.
	mux.Handle(catalogv1connect.NewCatalogServiceHandler(catalogService, limit))
	// The same for inventory: its address prefix is /boldly.inventory.v1.InventoryService/. It gets the pool
	// itself, not only the queries, because placing a hold needs a transaction.
	mux.Handle(inventoryv1connect.NewInventoryServiceHandler(inventory.NewService(pool, holdTTL, logger), limit))
	mux.Handle(bookingv1connect.NewBookingServiceHandler(booking.NewService(pool, logger), limit))
	mux.Handle(pricingv1connect.NewPricingServiceHandler(pricing.NewService(db.New(pool), logger), limit))

	// root comes first: health calls go straight to their handler, every other request through the access log to
	// mux. Health calls stay out of the access log because compose asks every few seconds (ADR 0015 rule 5).
	// shortcut: nothing counts health calls yet, so a flood would go unnoticed (#17).
	root := http.NewServeMux()
	// The engine is ready when Postgres answers: without Postgres it can't serve anything (internal/health).
	// pool.Ping without brackets hands over the function itself, not its result; Ready calls it on every request.
	root.Handle("GET /readyz", health.Ready(pool.Ping))
	root.Handle("GET /livez", health.Live()) // alive whenever it answers; only Kubernetes asks (phase 4)
	root.Handle("/", telemetry.WithAccessLog(mux, logger))
	return root
}
