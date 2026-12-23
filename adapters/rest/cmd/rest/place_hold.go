// PlaceHold: POST /v1/holds, which asks the engine to hold cabins and trek places for the customer.

package main

import (
	"context"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// PlaceHold answers POST /v1/holds: it passes the body and the Idempotency-Key to the engine and translates the
// answer. The customer isn't handled here: callerHeaders adds it to the engine call (caller_headers.go).
func (s server) PlaceHold(ctx context.Context, req api.PlaceHoldRequestObject) (api.PlaceHoldResponseObject, error) {
	// req.Body is never nil: openapi.yaml requires a body, and the request check refuses a request without one.
	cabins := make([]*inventoryv1.CabinClaim, len(req.Body.Cabins))
	for i, c := range req.Body.Cabins {
		cabins[i] = &inventoryv1.CabinClaim{CabinClassId: c.CabinClassId.String(), Cabins: c.Cabins}
	}
	var treks []*inventoryv1.TrekClaim
	if req.Body.Treks != nil { // a pointer, because the field is optional: nil when the client left it out
		for _, t := range *req.Body.Treks {
			treks = append(treks, &inventoryv1.TrekClaim{TrekId: t.TrekId.String(), Places: t.Places})
		}
	}
	resp, err := s.engine.PlaceHold(ctx, connect.NewRequest(&inventoryv1.PlaceHoldRequest{
		VoyageId:       req.Body.VoyageId.String(),
		Cabins:         cabins,
		Treks:          treks,
		Currency:       fromCurrency(req.Body.Currency),
		IdempotencyKey: req.Params.IdempotencyKey,
	}))
	if err != nil {
		return placeHoldProblem(err)
	}

	hold, err := toHold(resp.Msg.GetHold())
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	// For a retry the engine gives the first hold again, and the client gets the same 201 as the first time.
	return api.PlaceHold201JSONResponse{
		Body:    hold,
		Headers: api.PlaceHold201ResponseHeaders{Location: "/v1/holds/" + hold.Id.String()},
	}, nil
}

// placeHoldProblem turns an error from the engine into one of the answers openapi.yaml lists for POST /v1/holds;
// anything else is our fault and goes back as an error (500, 503 or 504, handler.go).
func placeHoldProblem(err error) (api.PlaceHoldResponseObject, error) {
	problem, ok := clientProblem(err)
	if !ok {
		return nil, fmt.Errorf("place hold in the engine: %w", err)
	}
	switch problem.Status {
	case http.StatusBadRequest:
		return api.PlaceHold400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnauthorized:
		return api.PlaceHold401ApplicationProblemPlusJSONResponse{
			UnauthorizedApplicationProblemPlusJSONResponse: api.UnauthorizedApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusNotFound:
		return api.PlaceHold404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusConflict:
		return api.PlaceHold409ApplicationProblemPlusJSONResponse{
			ConflictApplicationProblemPlusJSONResponse: api.ConflictApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnprocessableEntity:
		return api.PlaceHold422ApplicationProblemPlusJSONResponse{
			KeyReusedApplicationProblemPlusJSONResponse: api.KeyReusedApplicationProblemPlusJSONResponse(problem),
		}, nil
	default:
		return nil, fmt.Errorf("place hold in the engine: %w", err)
	}
}
