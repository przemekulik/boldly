// Command engine runs the Boldly engine: all business logic, served over Connect.
package main

import (
	"cmp"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/przemekulik/boldly/engine/internal/catalog"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

func main() {
	mux := http.NewServeMux()
	mux.Handle(catalogv1connect.NewCatalogServiceHandler(&catalog.Service{}))

	// shortcut: HTTP/1.1 only, enough for Connect+JSON; enable unencrypted HTTP/2 when a gRPC client arrives (phase 7).
	port := cmp.Or(os.Getenv("ENGINE_PORT"), "8080") // first non-empty value wins
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // drop clients that never finish sending headers
	}

	log.Printf("engine listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
