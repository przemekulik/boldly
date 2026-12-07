// Tests for the adapter's router (handler.go): the OpenAPI file, and errors as Problem Details. No engine needed,
// so they also run in task test-quick.

package main

import (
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

// Every error is answered as Problem Details, with the status openapi.yaml promises.
func TestErrorsAreProblemDetails(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantDetail string // text the detail must contain
	}{
		{name: "id that is not a UUID gives 400", path: "/v1/voyages/abc", wantStatus: 400, wantDetail: "id"},
		{name: "page size that is not a number gives 400", path: "/v1/voyages?pageSize=abc", wantStatus: 400, wantDetail: "pageSize"},
		{name: "unknown address gives 404", path: "/v1/starships", wantStatus: 404, wantDetail: "/v1/starships"},
		// shortcut: until step 6d, both operations fail on purpose; these two rows change then.
		{name: "voyage list gives 500 until 6d", path: "/v1/voyages", wantStatus: 500, wantDetail: "internal error"},
		{name: "one voyage gives 500 until 6d", path: "/v1/voyages/00000003-0000-7000-8000-000000000004", wantStatus: 500, wantDetail: "internal error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), nil).ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))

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
