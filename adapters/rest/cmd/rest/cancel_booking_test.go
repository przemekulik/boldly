// Tests for PUT /v1/bookings/{reference}/cancellation (cancel_booking.go), through the whole router, with a fake
// engine.

package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// putCancellation sends PUT /v1/bookings/{reference}/cancellation, without a body, with Elena as the customer.
func putCancellation(engine *fakeEngine, reference string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPut, "/v1/bookings/"+reference+"/cancellation", nil)
	r.Header.Set(caller.CustomerHeader, "00000005-0000-7000-8000-000000000001")
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)
	return w
}

func TestCancelBookingGives200WithBookingAndPassesReferenceOn(t *testing.T) {
	cancelledGsd := "3026.977"
	engine := &fakeEngine{booking: &bookingv1.Booking{
		Reference:      "BLD-7Q4K2",
		VoyageId:       voyageID,
		Cabins:         []*bookingv1.BookedCabins{{CabinClassId: cabinClassID, Cabins: 1, Price: euros(7500)}},
		Total:          euros(7500),
		Travellers:     []*bookingv1.Traveller{{GivenName: "Oru"}},
		ConfirmedAt:    timestamppb.New(time.Date(2026, 12, 23, 11, 45, 0, 0, time.UTC)),
		ConfirmedAtGsd: "3026.976",
		Status:         bookingv1.BookingStatus_BOOKING_STATUS_CANCELLED,
		CancelledAt:    timestamppb.New(time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC)),
		CancelledAtGsd: &cancelledGsd,
	}}

	w := putCancellation(engine, "BLD-7Q4K2")

	// The whole answer, so a field that goes missing shows up. No treks gives an empty list, not null, and the
	// prices stay.
	want := `{"cabins":[{"cabinClassId":"` + cabinClassID + `","cabins":1,"price":{"amount":750000,"currency":"EUR"}}],` +
		`"cancelledAt":"2026-12-23T18:30:00Z","cancelledAtGsd":"3026.977",` +
		`"confirmedAt":"2026-12-23T11:45:00Z","confirmedAtGsd":"3026.976","reference":"BLD-7Q4K2",` +
		`"status":"cancelled","total":{"amount":750000,"currency":"EUR"},` +
		`"travellers":[{"givenName":"Oru"}],"treks":[],"voyageId":"` + voyageID + `"}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", w.Code, got, want)
	}
	if got := engine.gotCancel.GetReference(); got != "BLD-7Q4K2" {
		t.Errorf("the engine was asked to cancel %q, want BLD-7Q4K2", got)
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; what is our fault stays
// hidden.
func TestCancelBookingEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"input the engine refuses gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"no valid customer gives 401", connect.CodeUnauthenticated, 401, "engine says"},
		{"unknown booking gives 404", connect.CodeNotFound, 404, "engine says"},
		{"departed voyage gives 409", connect.CodeFailedPrecondition, 409, "engine says"},
		{"engine not reachable gives 503 without details", connect.CodeUnavailable, 503, "try again later"},
		{"the engine's own failure gives 500 without details", connect.CodeInternal, 500, `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := putCancellation(&fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}, "BLD-7Q4K2")
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestCancelBookingWithUnknownStatusGives500(t *testing.T) {
	w := putCancellation(&fakeEngine{booking: &bookingv1.Booking{Reference: "BLD-7Q4K2", VoyageId: voyageID}}, "BLD-7Q4K2")
	if w.Code != http.StatusInternalServerError {
		t.Errorf("got %d %s, want 500", w.Code, w.Body)
	}
}

func TestCancelBookingWithMalformedReferenceGives400AndNoEngineCall(t *testing.T) {
	for _, reference := range []string{"7Q4K2", "bld-7q4k2", "BLD-7Q4KO", "BLD-7Q4K22"} {
		t.Run(reference, func(t *testing.T) {
			engine := &fakeEngine{}
			w := putCancellation(engine, reference)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "reference") {
				t.Errorf("got %d %s, want 400 naming reference", w.Code, w.Body)
			}
			if engine.gotCancel != nil {
				t.Error("the engine was called, want no call")
			}
		})
	}
}
