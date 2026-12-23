// Tests for POST /v1/bookings (create_booking.go), through the whole router, with a fake engine.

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
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"

	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

const bookedHold = "0193f6a1-0000-7000-8000-000000000001"

// The travellers of openapi.yaml's example: Oru has a single name.
const bookingBody = `{"holdId":"` + bookedHold + `","travellers":[` +
	`{"givenName":"Elena","familyName":"Marsh"},{"givenName":"Oru"}]}`

// postBooking sends POST /v1/bookings with body, Elena as the customer and the given key ("" for none).
func postBooking(engine *fakeEngine, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v1/bookings", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(caller.CustomerHeader, "00000005-0000-7000-8000-000000000001")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)
	return w
}

func TestCreateBookingGives201WithBookingAndPassesRequestOn(t *testing.T) {
	family := "Marsh"
	travellers := []*bookingv1.Traveller{{GivenName: "Elena", FamilyName: &family}, {GivenName: "Oru"}}
	engine := &fakeEngine{booking: &bookingv1.Booking{
		Reference:      "BLD-7Q4K2",
		VoyageId:       voyageID,
		Cabins:         []*bookingv1.BookedCabins{{CabinClassId: cabinClassID, Cabins: 1, Price: euros(7500)}},
		Treks:          []*bookingv1.BookedTrek{{TrekId: trekID, Places: 2, Price: euros(300)}},
		Total:          euros(8100),
		Travellers:     travellers,
		ConfirmedAt:    timestamppb.New(time.Date(2026, 12, 23, 11, 45, 0, 0, time.UTC)),
		ConfirmedAtGsd: "3026.976",
		Status:         bookingv1.BookingStatus_BOOKING_STATUS_CONFIRMED,
	}}

	w := postBooking(engine, "key-1", bookingBody)

	// The whole answer, so a field that goes missing shows up. Oru has no familyName, not an empty one, and a
	// confirmed booking no cancelledAt.
	want := `{"cabins":[{"cabinClassId":"` + cabinClassID + `","cabins":1,"price":{"amount":750000,"currency":"EUR"}}],` +
		`"confirmedAt":"2026-12-23T11:45:00Z","confirmedAtGsd":"3026.976","reference":"BLD-7Q4K2","status":"confirmed",` +
		`"total":{"amount":810000,"currency":"EUR"},` +
		`"travellers":[{"familyName":"Marsh","givenName":"Elena"},{"givenName":"Oru"}],` +
		`"treks":[{"places":2,"price":{"amount":30000,"currency":"EUR"},"trekId":"` + trekID + `"}],` +
		`"voyageId":"` + voyageID + `"}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusCreated || got != want {
		t.Errorf("got %d %s, want 201 %s", w.Code, got, want)
	}
	if got := w.Header().Get("Location"); got != "/v1/bookings/BLD-7Q4K2" {
		t.Errorf("got Location %q, want the booking's address", got)
	}
	wantReq := &bookingv1.ConfirmHoldRequest{HoldId: bookedHold, Travellers: travellers, IdempotencyKey: "key-1"}
	if diff := cmp.Diff(wantReq, engine.gotConfirm, protocmp.Transform()); diff != "" {
		t.Errorf("request to the engine (-want +got):\n%s", diff)
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; the engine's own failure
// stays hidden.
func TestCreateBookingEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"too many travellers gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"no valid customer gives 401", connect.CodeUnauthenticated, 401, "engine says"},
		{"unknown hold gives 404", connect.CodeNotFound, 404, "engine says"},
		{"expired hold gives 409", connect.CodeFailedPrecondition, 409, "engine says"},
		{"key reused for a different request gives 422", connect.CodeAlreadyExists, 422, "engine says"},
		{"engine not reachable gives 503 without details", connect.CodeUnavailable, 503, "try again later"},
		{"the engine's own failure gives 500 without details", connect.CodeInternal, 500, `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}
			w := postBooking(engine, "key-1", bookingBody)
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

// What breaks a rule in openapi.yaml is refused in the API's own names, before the engine is asked.
func TestCreateBookingBadRequestsGive400AndNoEngineCall(t *testing.T) {
	const hold = `{"holdId":"` + bookedHold + `",`
	tests := []struct {
		name, key, body string
		wantDetail      string
	}{
		{"no key", "", bookingBody, "Idempotency-Key is missing"},
		{"hold id that isn't a UUID", "k", `{"holdId":"my-hold","travellers":[{"givenName":"Oru"}]}`, "holdId"},
		{"no travellers", "k", hold + `"travellers":[]}`, "travellers"},
		{"traveller without a given name", "k", hold + `"travellers":[{"familyName":"Marsh"}]}`, "travellers.0.givenName"},
		{"given name of only spaces", "k", hold + `"travellers":[{"givenName":"  "}]}`, "travellers.0.givenName"},
		{"empty family name", "k", hold + `"travellers":[{"givenName":"Oru","familyName":""}]}`, "travellers.0.familyName"},
		{"given name of 101 characters", "k",
			hold + `"travellers":[{"givenName":"` + strings.Repeat("a", 101) + `"}]}`, "travellers.0.givenName"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{}
			w := postBooking(engine, tt.key, tt.body)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tt.wantDetail) {
				t.Errorf("got %d %s, want 400 naming %s", w.Code, w.Body, tt.wantDetail)
			}
			if engine.gotConfirm != nil {
				t.Error("the engine was called, want no call")
			}
		})
	}
}
