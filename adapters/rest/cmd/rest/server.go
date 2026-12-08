// server: the REST API's operations, the methods the generated code calls (api.StrictServerInterface).

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
)

// server answers the REST API's operations by asking the engine.
type server struct {
	engine catalogv1connect.CatalogServiceClient // the engine's catalog; a fake one in tests
}

// Compile-time check that server has every method the generated code calls.
var _ api.StrictServerInterface = server{}

// errNotImplemented is what ListVoyages returns until step 6d makes it ask the engine.
var errNotImplemented = errors.New("not implemented yet")

// ListVoyages answers GET /v1/voyages.
func (server) ListVoyages(context.Context, api.ListVoyagesRequestObject) (api.ListVoyagesResponseObject, error) {
	return nil, errNotImplemented
}

// GetVoyage answers GET /v1/voyages/{id}: it asks the engine for the voyage and translates the answer.
func (s server) GetVoyage(ctx context.Context, req api.GetVoyageRequestObject) (api.GetVoyageResponseObject, error) {
	resp, err := s.engine.GetVoyage(ctx, connect.NewRequest(&catalogv1.GetVoyageRequest{Id: req.Id.String()}))
	if err != nil {
		problem, ok := clientProblem(err)
		switch {
		case !ok: // our fault: the generated code passes it to internalError (handler.go), which answers 500
			return nil, fmt.Errorf("get voyage %s from the engine: %w", req.Id, err)
		case problem.Status == http.StatusNotFound:
			return api.GetVoyage404ApplicationProblemPlusJSONResponse{
				NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
			}, nil
		default: // 400
			return api.GetVoyage400ApplicationProblemPlusJSONResponse{
				BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
			}, nil
		}
	}

	voyage, err := toVoyage(resp.Msg.GetVoyage())
	if err != nil {
		return nil, err // our fault, as above
	}
	return api.GetVoyage200JSONResponse(voyage), nil
}
