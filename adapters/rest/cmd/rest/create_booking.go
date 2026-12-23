// CreateBooking: POST /v1/bookings, which asks the engine to confirm a hold for the customer.

package main

import (
	"context"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// CreateBooking answers POST /v1/bookings: it passes the body and the Idempotency-Key to the engine and translates
// the answer. For a REST client this creates a booking; the engine calls the same thing confirming a hold (ADR 0017).
// callerHeaders adds the customer to the engine call, as for PlaceHold.
func (s server) CreateBooking(ctx context.Context, req api.CreateBookingRequestObject) (api.CreateBookingResponseObject, error) {
	// req.Body is never nil, as in PlaceHold.
	travellers := make([]*bookingv1.Traveller, len(req.Body.Travellers))
	for i, t := range req.Body.Travellers {
		// FamilyName is a pointer on both sides: nil, left out, stays nil.
		travellers[i] = &bookingv1.Traveller{GivenName: t.GivenName, FamilyName: t.FamilyName}
	}
	resp, err := s.engine.ConfirmHold(ctx, connect.NewRequest(&bookingv1.ConfirmHoldRequest{
		HoldId:         req.Body.HoldId.String(),
		Travellers:     travellers,
		IdempotencyKey: req.Params.IdempotencyKey,
	}))
	if err != nil {
		return createBookingProblem(err)
	}

	booking, err := toBooking(resp.Msg.GetBooking())
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	// For a retry the engine gives the first booking again, and the client gets the same 201 as the first time.
	return api.CreateBooking201JSONResponse{
		Body:    booking,
		Headers: api.CreateBooking201ResponseHeaders{Location: "/v1/bookings/" + booking.Reference},
	}, nil
}

// createBookingProblem turns an error from the engine into one of the answers openapi.yaml lists for
// POST /v1/bookings; anything else is our fault and goes back as an error (500, 503 or 504, handler.go).
func createBookingProblem(err error) (api.CreateBookingResponseObject, error) {
	problem, ok := clientProblem(err)
	if !ok {
		return nil, fmt.Errorf("confirm hold in the engine: %w", err)
	}
	switch problem.Status {
	case http.StatusBadRequest:
		return api.CreateBooking400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnauthorized:
		return api.CreateBooking401ApplicationProblemPlusJSONResponse{
			UnauthorizedApplicationProblemPlusJSONResponse: api.UnauthorizedApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusNotFound:
		return api.CreateBooking404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusConflict:
		return api.CreateBooking409ApplicationProblemPlusJSONResponse{
			ConflictApplicationProblemPlusJSONResponse: api.ConflictApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnprocessableEntity:
		return api.CreateBooking422ApplicationProblemPlusJSONResponse{
			KeyReusedApplicationProblemPlusJSONResponse: api.KeyReusedApplicationProblemPlusJSONResponse(problem),
		}, nil
	default:
		return nil, fmt.Errorf("confirm hold in the engine: %w", err)
	}
}
