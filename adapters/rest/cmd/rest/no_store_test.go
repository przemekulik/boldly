// Tests for noStoreForCustomers (no_store.go), through the whole router, with a fake engine.

package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
)

func TestOnlyAnswersForCustomersForbidCaching(t *testing.T) {
	notFound := connect.NewError(connect.CodeNotFound, errors.New("not found"))
	tests := []struct {
		name       string
		engine     *fakeEngine
		path       string
		wantStatus int
		want       string // the Cache-Control header; "" for none
	}{
		{"booking gives no-store", &fakeEngine{booking: engineBooking()}, "/v1/bookings/BLD-7Q4K2", 200, "no-store"},
		{"hold gives no-store", &fakeEngine{hold: engineHold()}, "/v1/holds/" + holdID, 200, "no-store"},
		{"booking not found gives no-store", &fakeEngine{err: notFound}, "/v1/bookings/BLD-7Q4K2", 404, "no-store"},
		{"malformed reference gives no-store", &fakeEngine{}, "/v1/bookings/x", 400, "no-store"},
		{"voyage, which is public, stays cacheable", &fakeEngine{voyage: engineVoyage()}, "/v1/voyages/" + voyageID, 200, ""},
		{"unknown address gives nothing", &fakeEngine{}, "/v1/starships", 404, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), tt.engine).
				ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if got := w.Header().Get("Cache-Control"); w.Code != tt.wantStatus || got != tt.want {
				t.Errorf("got %d with Cache-Control %q, want %d with %q", w.Code, got, tt.wantStatus, tt.want)
			}
		})
	}
}
