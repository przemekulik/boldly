// newHandler: the router, which decides which code answers which address.

package main

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/przemekulik/boldly/engine/internal/catalog"
	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// newHandler builds the router: it decides which code answers which address.
// run uses it for the real server; main_test.go uses it for a test server.
func newHandler(pool *pgxpool.Pool, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(catalogv1connect.NewCatalogServiceHandler(catalog.NewService(db.New(pool), logger)))
	return mux
}
