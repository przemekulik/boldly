// Tests for GET /v1/holds/{id} (get_hold.go), through the whole router, with a fake engine. That no cache may keep the
// answer: no_store_test.go.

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

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

const holdID = "0193f6a1-0000-7000-8000-000000000001"

// euros is an amount as the engine sends it, given in whole euros.
func euros(whole int64) *pricingv1.Money {
	return &pricingv1.Money{Currency: pricingv1.Currency_CURRENCY_EUR, Amount: whole * 100}
}

// engineHold is an active hold on 1 cabin and 2 places on a trek as the engine sends it.
func engineHold() *inventoryv1.Hold {
	return &inventoryv1.Hold{
		Id:           holdID,
		VoyageId:     voyageID,
		Cabins:       []*inventoryv1.HeldCabins{{CabinClassId: cabinClassID, Cabins: 1, Price: euros(7500)}},
		Treks:        []*inventoryv1.HeldTrek{{TrekId: trekID, Places: 2, Price: euros(300)}},
		Total:        euros(8100),
		ExpiresAt:    timestamppb.New(time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)),
		ExpiresAtGsd: "3026.976",
		Status:       inventoryv1.HoldStatus_HOLD_STATUS_ACTIVE,
	}
}

// getHold sends GET /v1/holds/{id} with Elena as the customer.
func getHold(engine *fakeEngine, id string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/v1/holds/"+id, nil)
	r.Header.Set(caller.CustomerHeader, "00000005-0000-7000-8000-000000000001")
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)
	return w
}

func TestGetHoldGives200WithHoldAndPassesIDOn(t *testing.T) {
	engine := &fakeEngine{hold: engineHold()}

	w := getHold(engine, holdID)

	// The whole answer, so a field that goes missing shows up.
	want := `{"cabins":[{"cabinClassId":"` + cabinClassID + `","cabins":1,` +
		`"price":{"amount":750000,"currency":"EUR"}}],"expiresAt":"2026-12-23T12:00:00Z",` +
		`"expiresAtGsd":"3026.976","id":"` + holdID + `","status":"active",` +
		`"total":{"amount":810000,"currency":"EUR"},` +
		`"treks":[{"places":2,"price":{"amount":30000,"currency":"EUR"},"trekId":"` + trekID + `"}],` +
		`"voyageId":"` + voyageID + `"}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", w.Code, got, want)
	}
	if got := engine.gotGetHold.GetId(); got != holdID {
		t.Errorf("the engine was asked for %q, want %s", got, holdID)
	}
}

// What the REST API can't show is our fault: 500, never a hold with a wrong or missing price.
func TestGetHoldTheAPICannotShowGives500(t *testing.T) {
	tests := []struct {
		name   string
		change func(*inventoryv1.Hold) // breaks a good hold
	}{
		{"broken trek id", func(h *inventoryv1.Hold) { h.Treks[0].TrekId = "spacewalk" }},
		{"cabins without a price", func(h *inventoryv1.Hold) { h.Cabins[0].Price = nil }},
		{"trek without a price", func(h *inventoryv1.Hold) { h.Treks[0].Price = nil }},
		{"no total", func(h *inventoryv1.Hold) { h.Total = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hold := engineHold()
			tt.change(hold)
			if w := getHold(&fakeEngine{hold: hold}, holdID); w.Code != http.StatusInternalServerError {
				t.Errorf("got %d %s, want 500", w.Code, w.Body)
			}
		})
	}
}

func TestGetHoldWithUnknownStatusGives500(t *testing.T) {
	hold := engineHold()
	hold.Status = inventoryv1.HoldStatus_HOLD_STATUS_UNSPECIFIED
	if w := getHold(&fakeEngine{hold: hold}, holdID); w.Code != http.StatusInternalServerError {
		t.Errorf("got %d %s, want 500", w.Code, w.Body)
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; what is our fault stays
// hidden.
func TestGetHoldEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"input the engine refuses gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"no valid customer gives 401", connect.CodeUnauthenticated, 401, "engine says"},
		{"unknown hold gives 404", connect.CodeNotFound, 404, "engine says"},
		{"engine not reachable gives 503 without details", connect.CodeUnavailable, 503, "try again later"},
		{"the engine's own failure gives 500 without details", connect.CodeInternal, 500, `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := getHold(&fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}, holdID)
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestGetHoldWithIDThatIsNoUUIDGives400AndNoEngineCall(t *testing.T) {
	engine := &fakeEngine{}
	w := getHold(engine, "my-hold")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "id: ") {
		t.Errorf("got %d %s, want 400 naming id", w.Code, w.Body)
	}
	if engine.gotGetHold != nil {
		t.Error("the engine was called, want no call")
	}
}
