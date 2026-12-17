// Tests for the adapter's router (handler.go): the OpenAPI file, and errors as Problem Details. No engine needed,
// so they also run in task test-quick.

package main

import (
	"cmp"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/przemekulik/boldly/adapters/rest"
)

// The running adapter serves its own OpenAPI file, exactly as it is in the repo.
func TestOpenAPIFileIsServed(t *testing.T) {
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), nil).ServeHTTP(w, httptest.NewRequest("GET", "/v1/openapi.yaml", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "application/yaml" {
		t.Errorf("got Content-Type %q, want application/yaml", got)
	}
	if body, _ := io.ReadAll(w.Body); string(body) != string(rest.OpenAPI) {
		t.Error("the served file differs from openapi.yaml")
	}
}

// /readyz answers ready without any engine (ADR 0015 rule 2), not 404 from the check against openapi.yaml (which
// doesn't list it), and writes no log line (rule 5).
func TestReadyWithoutEngineGivesReadyAndNoLogLine(t *testing.T) {
	var log strings.Builder
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.NewJSONHandler(&log, nil)), nil).ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))

	if w.Code != http.StatusOK {
		t.Errorf("got status %d, want 200", w.Code)
	}
	if log.Len() != 0 {
		t.Errorf("got log lines, want none:\n%s", log.String())
	}
}

// Every error is answered as Problem Details, with the status openapi.yaml promises.
func TestErrorsAreProblemDetails(t *testing.T) {
	tests := []struct {
		name       string
		method     string // "" means GET
		path       string
		wantStatus int
		wantDetail string // text the detail must contain
	}{
		{name: "id that is not a UUID gives 400", path: "/v1/voyages/abc", wantStatus: 400, wantDetail: "id"},
		{name: "page size that is not a number gives 400", path: "/v1/voyages?pageSize=abc", wantStatus: 400, wantDetail: "pageSize"},
		{name: "unknown address gives 404", path: "/v1/starships", wantStatus: 404, wantDetail: "/v1/starships"},
		{name: "wrong method on an address that exists gives 405", method: "POST", path: "/v1/voyages",
			wantStatus: 405, wantDetail: "POST is not allowed at /v1/voyages"},
		{name: "page size below the contract's minimum gives 400 in the API's names", path: "/v1/voyages?pageSize=-1",
			wantStatus: 400, wantDetail: "pageSize: number must be at least 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), nil).ServeHTTP(w, httptest.NewRequest(cmp.Or(tt.method, "GET"), tt.path, nil))

			if w.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", w.Code, tt.wantStatus)
			}
			if got := w.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("got Content-Type %q, want application/problem+json", got)
			}
			var problem struct {
				Title  string `json:"title"`
				Status int    `json:"status"`
				Detail string `json:"detail"`
			}
			if err := json.NewDecoder(w.Body).Decode(&problem); err != nil {
				t.Fatalf("answer is not JSON: %v", err)
			}
			if problem.Status != tt.wantStatus || problem.Title != http.StatusText(tt.wantStatus) {
				t.Errorf("got status %d title %q, want %d %q", problem.Status, problem.Title, tt.wantStatus, http.StatusText(tt.wantStatus))
			}
			if !strings.Contains(problem.Detail, tt.wantDetail) {
				t.Errorf("got detail %q, want it to contain %q", problem.Detail, tt.wantDetail)
			}
		})
	}
}

// A 405 answer names the methods the address does allow, as HTTP requires.
func TestWrongMethodNamesTheAllowedOnes(t *testing.T) {
	w := httptest.NewRecorder()
	newHandler(slog.New(slog.DiscardHandler), nil).ServeHTTP(w, httptest.NewRequest("DELETE", "/v1/voyages/"+voyageID, nil))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("got status %d, want 405", w.Code)
	}
	if got := w.Header().Get("Allow"); got != "GET" {
		t.Errorf("got Allow %q, want GET", got)
	}
}
