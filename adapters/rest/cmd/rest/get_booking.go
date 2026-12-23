// GetBooking: GET /v1/bookings/{reference}, which asks the engine for the customer's booking.

package main

import (
	"context"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// GetBooking answers GET /v1/bookings/{reference}: it passes the reference to the engine and
// translates the answer. callerHeaders adds the customer to the engine call, as for PlaceHold.
func (s server) GetBooking(ctx context.Context, req api.GetBookingRequestObject) (api.GetBookingResponseObject, error) {
	resp, err := s.engine.GetBooking(ctx, connect.NewRequest(&bookingv1.GetBookingRequest{Reference: req.Reference}))
	if err != nil {
		return getBookingProblem(err)
	}
	booking, err := toBooking(resp.Msg.GetBooking())
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	return api.GetBooking200JSONResponse(booking), nil
}

// getBookingProblem turns an error from the engine into one of the answers openapi.yaml lists for this address;
// anything else is our fault and goes back as an error (500, 503 or 504, handler.go).
func getBookingProblem(err error) (api.GetBookingResponseObject, error) {
	problem, ok := clientProblem(err)
	if !ok {
		return nil, fmt.Errorf("get booking from the engine: %w", err)
	}
	switch problem.Status {
	case http.StatusBadRequest:
		return api.GetBooking400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnauthorized:
		return api.GetBooking401ApplicationProblemPlusJSONResponse{
			UnauthorizedApplicationProblemPlusJSONResponse: api.UnauthorizedApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusNotFound:
		return api.GetBooking404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
		}, nil
	default:
		return nil, fmt.Errorf("get booking from the engine: %w", err)
	}
}
