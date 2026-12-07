// server: the REST API's operations, the methods the generated code calls (api.StrictServerInterface).

package main

import (
	"context"
	"errors"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// server answers the REST API's operations by asking the engine.
type server struct {
	engine catalogv1connect.CatalogServiceClient // the engine's catalog; a fake one in tests
}

// Compile-time check that server has every method the generated code calls.
var _ api.StrictServerInterface = server{}

// errNotImplemented is what both operations return until step 6d makes them ask the engine.
var errNotImplemented = errors.New("not implemented yet")

// ListVoyages answers GET /v1/voyages.
func (server) ListVoyages(context.Context, api.ListVoyagesRequestObject) (api.ListVoyagesResponseObject, error) {
	return nil, errNotImplemented
}

// GetVoyage answers GET /v1/voyages/{id}.
func (server) GetVoyage(context.Context, api.GetVoyageRequestObject) (api.GetVoyageResponseObject, error) {
	return nil, errNotImplemented
}
