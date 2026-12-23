// Tests for GET /v1/voyages/{id}/prices (get_voyage_prices.go), through the whole router, with a fake engine.

package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// getPrices sends GET /v1/voyages/{id}/prices, without a customer: prices are public.
func getPrices(engine *fakeEngine, id string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), engine).
		ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/voyages/"+id+"/prices", nil))
	return w
}

// enginePrices is a voyage's prices as the engine sends them, for one cabin class and one trek.
func enginePrices() *pricingv1.GetVoyagePricesResponse {
	return &pricingv1.GetVoyagePricesResponse{
		CabinClasses: []*pricingv1.CabinFares{{CabinClassId: cabinClassID, Fares: []*pricingv1.Money{
			{Currency: pricingv1.Currency_CURRENCY_CRD, Amount: 240000},
			{Currency: pricingv1.Currency_CURRENCY_EUR, Amount: 120000},
			{Currency: pricingv1.Currency_CURRENCY_USD, Amount: 130000},
		}}},
		Treks: []*pricingv1.TrekPrices{{TrekId: trekID, Prices: []*pricingv1.Money{
			{Currency: pricingv1.Currency_CURRENCY_EUR, Amount: 30000},
		}}},
	}
}

func TestGetVoyagePricesGives200WithPrices(t *testing.T) {
	tests := []struct {
		name   string
		prices *pricingv1.GetVoyagePricesResponse
		want   string // the whole answer, so a field that goes missing shows up
	}{
		{name: "prices are carried over in every currency", prices: enginePrices(),
			want: `{"cabinClasses":[{"cabinClassId":"` + cabinClassID + `","fares":[{"amount":240000,"currency":"CRD"},` +
				`{"amount":120000,"currency":"EUR"},{"amount":130000,"currency":"USD"}]}],` +
				`"treks":[{"prices":[{"amount":30000,"currency":"EUR"}],"trekId":"` + trekID + `"}]}`},
		{name: "nothing with a price gives empty lists, not null", prices: &pricingv1.GetVoyagePricesResponse{},
			want: `{"cabinClasses":[],"treks":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := getPrices(&fakeEngine{prices: tt.prices}, voyageID)
			if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusOK || got != tt.want {
				t.Errorf("got %d %s, want 200 %s", w.Code, got, tt.want)
			}
			if got := w.Header().Get("Cache-Control"); got != "" {
				t.Errorf("got Cache-Control %q, want none: prices are public, so caches may keep them", got)
			}
		})
	}
}

// What the REST API can't show is our fault: 500, never a wrong or half answer.
func TestGetVoyagePricesTheAPICannotShowGives500(t *testing.T) {
	tests := []struct {
		name   string
		change func(*pricingv1.GetVoyagePricesResponse) // breaks good prices
	}{
		{"unknown currency of a fare", func(p *pricingv1.GetVoyagePricesResponse) {
			p.CabinClasses[0].Fares[0].Currency = pricingv1.Currency_CURRENCY_UNSPECIFIED
		}},
		{"unknown currency of a trek", func(p *pricingv1.GetVoyagePricesResponse) { p.Treks[0].Prices[0].Currency = 99 }},
		{"broken cabin class id", func(p *pricingv1.GetVoyagePricesResponse) { p.CabinClasses[0].CabinClassId = "berth" }},
		{"broken trek id", func(p *pricingv1.GetVoyagePricesResponse) { p.Treks[0].TrekId = "spacewalk" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prices := enginePrices()
			tt.change(prices)
			if w := getPrices(&fakeEngine{prices: prices}, voyageID); w.Code != http.StatusInternalServerError {
				t.Errorf("got %d %s, want 500", w.Code, w.Body)
			}
		})
	}
}

// Each engine refusal becomes the status openapi.yaml lists, with the engine's message; what is our fault stays
// hidden.
func TestGetVoyagePricesEngineErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       connect.Code
		wantStatus int
		wantBody   string
	}{
		{"unknown voyage gives 404", connect.CodeNotFound, 404, "engine says"},
		{"input the engine refuses gives 400", connect.CodeInvalidArgument, 400, "engine says"},
		{"answer the contract doesn't list gives 500", connect.CodeFailedPrecondition, 500, `"detail":"internal error"`},
		{"engine not reachable gives 503 without details", connect.CodeUnavailable, 503, "try again later"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := getPrices(&fakeEngine{err: connect.NewError(tt.code, errors.New("engine says"))}, voyageID)
			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("got %d %s, want %d containing %s", w.Code, w.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
}
