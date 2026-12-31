// Tests for POST /v1/holds (place_hold.go), through the whole router, with a fake engine.

package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
	"github.com/przemekulik/boldly/internal/caller"
)

// The seed's Cygnus X-1 voyage with 2 Berths, 1 Flag Suite and 2 places on the Frontier spacewalk, as in openapi.yaml's
// example.
const holdBody = `{"voyageId":"00000003-0000-7000-8000-000000000002","currency":"EUR","cabins":[` +
	`{"cabinClassId":"00000004-0000-7000-8000-000000000001","cabins":2},` +
	`{"cabinClassId":"00000004-0000-7000-8000-000000000003","cabins":1}],` +
	`"treks":[{"trekId":"00000006-0000-7000-8000-000000000002","places":2}]}`

// postHold sends POST /v1/holds with body, Elena as the customer and the given key ("" for none).
func postHold(engine *fakeEngine, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v1/holds", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(caller.CustomerHeader, "00000005-0000-7000-8000-000000000001")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)
	return w
}

func TestPlaceHoldGives201WithHoldAndPassesRequestOn(t *testing.T) {
	engine := &fakeEngine{hold: engineHold()}
	w := postHold(engine, "key-1", holdBody)

	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"id":"0193f6a1-0000-7000-8000-000000000001"`) {
		t.Errorf("got %d %s, want 201 with the hold", w.Code, w.Body)
	}
	if got := w.Header().Get("Location"); got != "/v1/holds/0193f6a1-0000-7000-8000-000000000001" {
		t.Errorf("got Location %q, want the hold's address", got)
	}
	want := &inventoryv1.PlaceHoldRequest{
		VoyageId: "00000003-0000-7000-8000-000000000002",
		Cabins: []*inventoryv1.CabinClaim{
			{CabinClassId: "00000004-0000-7000-8000-000000000001", Cabins: 2},
			{CabinClassId: "00000004-0000-7000-8000-000000000003", Cabins: 1},
		},
		Treks:          []*inventoryv1.TrekClaim{{TrekId: "00000006-0000-7000-8000-000000000002", Places: 2}},
		Currency:       pricingv1.Currency_CURRENCY_EUR,
		IdempotencyKey: "key-1",
	}
	if diff := cmp.Diff(want, engine.gotHold, protocmp.Transform()); diff != "" {
		t.Errorf("request to the engine (-want +got):\n%s", diff)
	}
}

// Clients made before treks existed send no treks field.
func TestPlaceHoldWithoutTreksGives201AndEmptyList(t *testing.T) {
	hold := engineHold()
	hold.Treks = nil
	engine := &fakeEngine{hold: hold}
	w := postHold(engine, "key-1", `{"voyageId":"`+voyageID+`","currency":"USD",`+
		`"cabins":[{"cabinClassId":"`+cabinClassID+`","cabins":1}]}`)

	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"treks":[]`) {
		t.Errorf("got %d %s, want 201 with treks as an empty list", w.Code, w.Body)
	}
	if n := len(engine.gotHold.GetTreks()); n != 0 {
		t.Errorf("the engine was asked for %d treks, want none", n)
	}
}

// Without a currency nothing is guessed: the client must say what its customer pays in.
func TestPlaceHoldWithBadCurrencyGives400AndNoEngineCall(t *testing.T) {
	tests := []struct{ name, currency string }{
		{"no currency", ""},
		{"currency Boldly doesn't sell in", `"currency":"GBP",`},
		{"small letters", `"currency":"eur",`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{}
			w := postHold(engine, "key-1", strings.Replace(holdBody, `"currency":"EUR",`, tt.currency, 1))
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "currency") {
				t.Errorf("got %d %s, want 400 naming currency", w.Code, w.Body)
			}
			if engine.gotHold != nil {
				t.Error("the engine was called, want no call")
			}
		})
	}
}

func TestPlaceHoldWithBadTrekGives400AndNoEngineCall(t *testing.T) {
	tests := []struct{ name, treks string }{
		{"id that is no UUID", `[{"trekId":"spacewalk","places":1}]`},
		{"0 places", `[{"trekId":"` + trekID + `","places":0}]`},
		{"no number of places", `[{"trekId":"` + trekID + `"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := &fakeEngine{}
			w := postHold(engine, "key-1", `{"voyageId":"`+voyageID+`","currency":"EUR","cabins":[{"cabinClassId":"`+
				cabinClassID+`","cabins":1}],"treks":`+tt.treks+`}`)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "treks") {
				t.Errorf("got %d %s, want 400 naming treks", w.Code, w.Body)
			}
			if engine.gotHold != nil {
				t.Error("the engine was called, want no call")
			}
		})
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; the engine's own failure
// stays hidden.
func TestPlaceHoldEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"bad input gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"no valid customer gives 401", connect.CodeUnauthenticated, 401, "engine says"},
		{"unknown voyage gives 404", connect.CodeNotFound, 404, "engine says"},
		{"too few cabins or places left gives 409", connect.CodeFailedPrecondition, 409, "engine says"},
		{"key reused for a different request gives 422", connect.CodeAlreadyExists, 422, "engine says"},
		{"the engine's own failure gives 500 without details", connect.CodeInternal, 500, `"detail":"internal error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postHold(&fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}, "key-1", holdBody)
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}

func TestPlaceHoldWithoutKeyGives400AndNoEngineCall(t *testing.T) {
	engine := &fakeEngine{}
	w := postHold(engine, "", holdBody)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Idempotency-Key") {
		t.Errorf("got %d %s, want 400 naming Idempotency-Key", w.Code, w.Body)
	}
	if engine.gotHold != nil {
		t.Error("the engine was called, want no call")
	}
}

// The request check leaves the caller to the engine: a request without Boldly-Customer-Id still reaches it, and
// its "unauthenticated" becomes 401.
func TestPlaceHoldWithoutCustomerReachesEngineAndGives401(t *testing.T) {
	engine := &fakeEngine{err: connect.NewError(connect.CodeUnauthenticated, errors.New("caller unknown"))}
	r := httptest.NewRequest(http.MethodPost, "/v1/holds", strings.NewReader(holdBody))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "key-1")
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)

	if engine.gotHold == nil || w.Code != http.StatusUnauthorized {
		t.Errorf("got %d %s (engine called: %v), want 401 from the engine", w.Code, w.Body, engine.gotHold != nil)
	}
}
