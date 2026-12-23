// GetHold: GET /v1/holds/{id}, which asks the engine for the customer's hold.

package main

import (
	"context"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// GetHold answers GET /v1/holds/{id}: it passes the ID to the engine and translates the answer.
// callerHeaders adds the customer to the engine call, as for PlaceHold.
func (s server) GetHold(ctx context.Context, req api.GetHoldRequestObject) (api.GetHoldResponseObject, error) {
	resp, err := s.engine.GetHold(ctx, connect.NewRequest(&inventoryv1.GetHoldRequest{Id: req.Id.String()}))
	if err != nil {
		return getHoldProblem(err)
	}
	hold, err := toHold(resp.Msg.GetHold())
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	return api.GetHold200JSONResponse(hold), nil
}

// getHoldProblem turns an error from the engine into one of the answers openapi.yaml lists for this address;
// anything else is our fault and goes back as an error (500, 503 or 504, handler.go).
func getHoldProblem(err error) (api.GetHoldResponseObject, error) {
	problem, ok := clientProblem(err)
	if !ok {
		return nil, fmt.Errorf("get hold from the engine: %w", err)
	}
	switch problem.Status {
	case http.StatusBadRequest:
		return api.GetHold400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnauthorized:
		return api.GetHold401ApplicationProblemPlusJSONResponse{
			UnauthorizedApplicationProblemPlusJSONResponse: api.UnauthorizedApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusNotFound:
		return api.GetHold404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
		}, nil
	default:
		return nil, fmt.Errorf("get hold from the engine: %w", err)
	}
}
