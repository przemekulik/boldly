// server: the REST API's operations, the methods the generated code calls (api.StrictServerInterface).

package main

import (
	"context"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// server answers the REST API's operations by asking the engine.
type server struct {
	engine engineClient // the engine's services (engine_client.go); a fake one in tests
}

// Compile-time check that server has every method the generated code calls.
var _ api.StrictServerInterface = server{}

// ListVoyages answers GET /v1/voyages: it asks the engine for one page of voyages and translates the answer.
func (s server) ListVoyages(ctx context.Context, req api.ListVoyagesRequestObject) (api.ListVoyagesResponseObject, error) {
	// If the client left out pageSize or pageToken, it stays 0 or "": the engine reads those as "default" and
	// "first page".
	engineReq := &catalogv1.ListVoyagesRequest{}
	if size := req.Params.PageSize; size != nil {
		engineReq.PageSize = *size
	}
	if token := req.Params.PageToken; token != nil {
		engineReq.PageToken = *token
	}

	call := connect.NewRequest(engineReq)
	askForLanguage(call.Header(), req.Params.AcceptLanguage)
	resp, err := s.engine.ListVoyages(ctx, call)
	if err != nil {
		// openapi.yaml promises only 400 here (an empty list is still a page, so never 404); anything else is ours.
		problem, ok := clientProblem(err)
		if !ok || problem.Status != http.StatusBadRequest {
			return nil, fmt.Errorf("list voyages from the engine: %w", err)
		}
		return api.ListVoyages400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	}

	page := api.VoyagePage{Voyages: make([]api.Voyage, len(resp.Msg.GetVoyages()))} // [] rather than null when empty
	for i, v := range resp.Msg.GetVoyages() {
		if page.Voyages[i], err = toVoyage(v); err != nil {
			return nil, err // our fault, as in GetVoyage
		}
	}
	if token := resp.Msg.GetNextPageToken(); token != "" { // "" means the last page: leave the field out
		page.NextPageToken = &token
	}
	return api.ListVoyages200JSONResponse{
		Body: page,
		Headers: api.ListVoyages200ResponseHeaders{
			ContentLanguage: resp.Header().Get("Content-Language"), // the language the engine chose
			Vary:            varyLanguage,
		},
	}, nil
}

// GetVoyage answers GET /v1/voyages/{id}: it asks the engine for the voyage and translates the answer.
func (s server) GetVoyage(ctx context.Context, req api.GetVoyageRequestObject) (api.GetVoyageResponseObject, error) {
	call := connect.NewRequest(&catalogv1.GetVoyageRequest{Id: req.Id.String()})
	askForLanguage(call.Header(), req.Params.AcceptLanguage)
	resp, err := s.engine.GetVoyage(ctx, call)
	if err != nil {
		problem, ok := clientProblem(err)
		switch {
		case !ok: // our fault: the generated code passes it to internalError (handler.go), which answers 500
			return nil, fmt.Errorf("get voyage %s from the engine: %w", req.Id, err)
		case problem.Status == http.StatusNotFound:
			// The generated code has one answer type per status in openapi.yaml, so only answers the contract
			// describes can be returned. api.NotFound…(problem) changes only the type's name, not the content.
			return api.GetVoyage404ApplicationProblemPlusJSONResponse{
				NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
			}, nil
		case problem.Status == http.StatusBadRequest:
			return api.GetVoyage400ApplicationProblemPlusJSONResponse{
				BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
			}, nil
		default: // a status openapi.yaml doesn't promise here, e.g. 409: the engine broke the contract, our fault
			return nil, fmt.Errorf("get voyage %s from the engine: %w", req.Id, err)
		}
	}

	voyage, err := toVoyage(resp.Msg.GetVoyage())
	if err != nil {
		return nil, err // our fault, as above
	}
	return api.GetVoyage200JSONResponse{
		Body: voyage,
		Headers: api.GetVoyage200ResponseHeaders{
			ContentLanguage: resp.Header().Get("Content-Language"), // as in ListVoyages
			Vary:            varyLanguage,
		},
	}, nil
}

// GetVoyageAvailability answers GET /v1/voyages/{id}/availability: it asks the engine for the cabins and
// trek places left and translates the answer.
func (s server) GetVoyageAvailability(ctx context.Context, req api.GetVoyageAvailabilityRequestObject) (api.GetVoyageAvailabilityResponseObject, error) {
	resp, err := s.engine.GetVoyageAvailability(ctx,
		connect.NewRequest(&inventoryv1.GetVoyageAvailabilityRequest{VoyageId: req.Id.String()}))
	if err != nil {
		// The same answers as GetVoyage: 404 for an unknown voyage, 400 for bad input, anything else is ours.
		problem, ok := clientProblem(err)
		switch {
		case !ok:
			return nil, fmt.Errorf("get availability of voyage %s from the engine: %w", req.Id, err)
		case problem.Status == http.StatusNotFound:
			return api.GetVoyageAvailability404ApplicationProblemPlusJSONResponse{
				NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
			}, nil
		case problem.Status == http.StatusBadRequest:
			return api.GetVoyageAvailability400ApplicationProblemPlusJSONResponse{
				BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
			}, nil
		default: // a status openapi.yaml doesn't promise here: our fault, as in GetVoyage
			return nil, fmt.Errorf("get availability of voyage %s from the engine: %w", req.Id, err)
		}
	}

	availability, err := toAvailability(resp.Msg)
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	return api.GetVoyageAvailability200JSONResponse(availability), nil
}
