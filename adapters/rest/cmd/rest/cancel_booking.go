// CancelBooking: PUT /v1/bookings/{reference}/cancellation, which asks the engine to cancel the customer's booking.

package main

import (
	"context"
	"fmt"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// CancelBooking answers PUT /v1/bookings/{reference}/cancellation: it passes the reference to the engine and
// translates the answer. callerHeaders adds the customer to the engine call, as for PlaceHold.
func (s server) CancelBooking(ctx context.Context, req api.CancelBookingRequestObject) (api.CancelBookingResponseObject, error) {
	resp, err := s.engine.CancelBooking(ctx, connect.NewRequest(&bookingv1.CancelBookingRequest{Reference: req.Reference}))
	if err != nil {
		return cancelBookingProblem(err)
	}
	booking, err := toBooking(resp.Msg.GetBooking())
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	// The same 200 whether this request or an earlier one cancelled it (ADR 0018 rule 3).
	return api.CancelBooking200JSONResponse(booking), nil
}

// cancelBookingProblem turns an error from the engine into one of the answers openapi.yaml lists for this address;
// anything else is our fault and goes back as an error (500, 503 or 504, handler.go).
func cancelBookingProblem(err error) (api.CancelBookingResponseObject, error) {
	problem, ok := clientProblem(err)
	if !ok {
		return nil, fmt.Errorf("cancel booking in the engine: %w", err)
	}
	switch problem.Status {
	case http.StatusBadRequest:
		return api.CancelBooking400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusUnauthorized:
		return api.CancelBooking401ApplicationProblemPlusJSONResponse{
			UnauthorizedApplicationProblemPlusJSONResponse: api.UnauthorizedApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusNotFound:
		return api.CancelBooking404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
		}, nil
	case http.StatusConflict:
		return api.CancelBooking409ApplicationProblemPlusJSONResponse{
			ConflictApplicationProblemPlusJSONResponse: api.ConflictApplicationProblemPlusJSONResponse(problem),
		}, nil
	default:
		return nil, fmt.Errorf("cancel booking in the engine: %w", err)
	}
}
