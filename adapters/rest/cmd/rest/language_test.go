// Tests for the language of the voyage answers (language.go), through the whole router, with a fake engine.

package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// The client's wish reaches the engine as it was sent, and the engine's choice reaches the client.
func TestVoyageLanguage(t *testing.T) {
	tests := []struct {
		name string
		wish []string // the client's Accept-Language headers; nil for none
		want []string // what the engine gets
	}{
		{"wish list is passed on unchanged", []string{"pl-PL,pl;q=0.9"}, []string{"pl-PL,pl;q=0.9"}},
		{"no wish passes none on", nil, nil},
		{"empty wish is not an error", []string{""}, []string{""}},
		{"unreadable wish is not an error", []string{"pl;q=much;;,"}, []string{"pl;q=much;;,"}},
		{"wish list split over two headers is not an error", []string{"pl", "en;q=0.5"}, []string{"pl,en;q=0.5"}},
	}
	for _, path := range []string{"/v1/voyages", "/v1/voyages/" + voyageID} {
		for _, tt := range tests {
			t.Run(path+": "+tt.name, func(t *testing.T) {
				engine := &fakeEngine{voyage: engineVoyage(), voyages: []*catalogv1.Voyage{engineVoyage()}, language: "pl"}
				r := httptest.NewRequest(http.MethodGet, path, nil)
				for _, wish := range tt.wish {
					r.Header.Add("Accept-Language", wish)
				}
				w := httptest.NewRecorder()
				newHandler(slog.New(slog.DiscardHandler), engine).ServeHTTP(w, r)

				if w.Code != http.StatusOK {
					t.Fatalf("got status %d, want 200: %s", w.Code, w.Body)
				}
				if !slices.Equal(engine.gotLanguage, tt.want) {
					t.Errorf("engine got Accept-Language %q, want %q", engine.gotLanguage, tt.want)
				}
				if got := w.Header().Get("Content-Language"); got != "pl" {
					t.Errorf("got Content-Language %q, want the engine's choice, pl", got)
				}
				if got := w.Header().Get("Vary"); got != "Accept-Language" {
					t.Errorf("got Vary %q, want Accept-Language", got)
				}
			})
		}
	}
}
