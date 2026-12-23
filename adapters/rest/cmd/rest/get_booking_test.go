// Tests for GET /v1/bookings/{reference} (get_booking.go), through the whole router, with a fake engine. That no cache
// may keep the answer: no_store_test.go.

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

// engineBooking is a confirmed booking as the engine sends it.
func engineBooking() *bookingv1.Booking {
	return &bookingv1.Booking{
		Reference:      "BLD-7Q4K2",
		VoyageId:       voyageID,
		Cabins:         []*bookingv1.BookedCabins{{CabinClassId: cabinClassID, Cabins: 1, Price: euros(7500)}},
		Treks:          []*bookingv1.BookedTrek{{TrekId: trekID, Places: 1, Price: euros(300)}},
		Total:          euros(7800),
		Travellers:     []*bookingv1.Traveller{{GivenName: "Oru"}},
		ConfirmedAt:    timestamppb.New(time.Date(2026, 12, 23, 11, 45, 0, 0, time.UTC)),
		ConfirmedAtGsd: "3026.976",
		Status:         bookingv1.BookingStatus_BOOKING_STATUS_CONFIRMED,
	}
}

// getBooking sends GET /v1/bookings/{reference} with Elena as the customer.
func getBooking(engine *fakeEngine, reference string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/v1/bookings/"+reference, nil)
	r.Header.Set(caller.CustomerHeader, "00000005-0000-7000-8000-000000000001")
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)
	return w
}

func TestGetBookingGives200WithBookingAndPassesReferenceOn(t *testing.T) {
	engine := &fakeEngine{booking: engineBooking()}

	w := getBooking(engine, "BLD-7Q4K2")

	// The whole answer, so a field that goes missing shows up.
	want := `{"cabins":[{"cabinClassId":"` + cabinClassID + `","cabins":1,"price":{"amount":750000,"currency":"EUR"}}],` +
		`"confirmedAt":"2026-12-23T11:45:00Z","confirmedAtGsd":"3026.976","reference":"BLD-7Q4K2",` +
		`"status":"confirmed","total":{"amount":780000,"currency":"EUR"},"travellers":[{"givenName":"Oru"}],` +
		`"treks":[{"places":1,"price":{"amount":30000,"currency":"EUR"},"trekId":"` + trekID + `"}],` +
		`"voyageId":"` + voyageID + `"}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", w.Code, got, want)
	}
	if got := engine.gotGet.GetReference(); got != "BLD-7Q4K2" {
		t.Errorf("the engine was asked for %q, want BLD-7Q4K2", got)
	}
}

// What the engine sent can't be shown: a price without a currency would be a wrong price.
func TestGetBookingWithBrokenAnswerGives500(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(*bookingv1.Booking)
	}{
		{"trek id that isn't a UUID", func(b *bookingv1.Booking) { b.Treks[0].TrekId = "spacewalk" }},
		{"cabins without a price", func(b *bookingv1.Booking) { b.Cabins[0].Price = nil }},
		{"trek without a price", func(b *bookingv1.Booking) { b.Treks[0].Price = nil }},
		{"no total", func(b *bookingv1.Booking) { b.Total = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			booking := engineBooking()
			tt.spoil(booking)
			if w := getBooking(&fakeEngine{booking: booking}, "BLD-7Q4K2"); w.Code != http.StatusInternalServerError {
				t.Errorf("got %d %s, want 500", w.Code, w.Body)
			}
		})
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; what is our fault stays
// hidden.
func TestGetBookingEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"input the engine refuses gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"no valid customer gives 401", connect.CodeUnauthenticated, 401, "engine says"},
		{"unknown booking gives 404", connect.CodeNotFound, 404, "engine says"},
		{"engine not reachable gives 503 without details", connect.CodeUnavailable, 503, "try again later"},
		{"the engine's own failure gives 500 without details", connect.CodeInternal, 500, `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := getBooking(&fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}, "BLD-7Q4K2")
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestGetBookingWithMalformedReferenceGives400AndNoEngineCall(t *testing.T) {
	engine := &fakeEngine{}
	w := getBooking(engine, "bld-7q4k2")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "reference") {
		t.Errorf("got %d %s, want 400 naming reference", w.Code, w.Body)
	}
	if engine.gotGet != nil {
		t.Error("the engine was called, want no call")
	}
}
