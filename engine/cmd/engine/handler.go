// newHandler: the router, which decides which code answers which address, wrapped in the access log.

package main

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/catalog"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
	"github.com/przemekulik/boldly/internal/telemetry"
)

// newHandler builds the router, which decides which code answers which address, and wraps it in the access log
// middleware. run uses it for the real server; main_test.go uses it for a test server. logger has no "kind" yet:
// each part adds its own.
func newHandler(pool *pgxpool.Pool, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	catalogService := catalog.NewService(db.New(pool), logger) // the catalog adds its own kinds
	mux.Handle(catalogv1connect.NewCatalogServiceHandler(catalogService))
	return telemetry.WithAccessLog(mux, logger)
}
