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
	"os"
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
		key        string // Idempotency-Key; "" means none
		body       string // JSON request body; "" means none
		wantStatus int
		wantDetail string // text the detail must contain
	}{
		{name: "id that is not a UUID gives 400 saying so", path: "/v1/voyages/abc", wantStatus: 400, wantDetail: "id: string doesn't match the format \"uuid\" (not a UUID)"},
		{name: "UUID in the body that isn't one gives 400 naming the field", method: "POST", path: "/v1/holds", key: "k",
			body:       `{"voyageId":"abc","cabins":[{"cabinClassId":"00000004-0000-7000-8000-000000000001","cabins":1}]}`,
			wantStatus: 400, wantDetail: "voyageId: string doesn't match the format \"uuid\" (not a UUID)"},
		{name: "page size that is not a number gives 400", path: "/v1/voyages?pageSize=abc", wantStatus: 400, wantDetail: "pageSize"},
		{name: "key that is not UTF-8 gives 400 naming it", method: "POST", path: "/v1/holds", key: "caf\xe9", body: holdBody,
			wantStatus: 400, wantDetail: "Idempotency-Key is not valid UTF-8"},
		{name: "page token that is not UTF-8 gives 400 naming it", path: "/v1/voyages?pageToken=%ff",
			wantStatus: 400, wantDetail: "\"pageToken\" is not valid UTF-8"},
		{name: "body over 1 MB gives 413", method: "POST", path: "/v1/holds", key: "k",
			body: strings.Repeat(" ", maxBodyBytes) + holdBody, wantStatus: 413, wantDetail: "larger than 1 MB"},
		{name: "unknown address gives 404", path: "/v1/starships", wantStatus: 404, wantDetail: "/v1/starships"},
		{name: "wrong method on an address that exists gives 405", method: "POST", path: "/v1/voyages",
			wantStatus: 405, wantDetail: "POST is not allowed at /v1/voyages"},
		{name: "page size below the contract's minimum gives 400 in the API's names", path: "/v1/voyages?pageSize=-1",
			wantStatus: 400, wantDetail: "pageSize: number must be at least 0"},
		{name: "missing required header gives 400 saying it is missing", method: "POST", path: "/v1/holds",
			body: holdBody, wantStatus: 400, wantDetail: "Idempotency-Key is missing"},
		{name: "missing body gives 400 saying it is missing", method: "POST", path: "/v1/holds", key: "k",
			wantStatus: 400, wantDetail: "the request body is missing"},
		{name: "field in the body that breaks a rule gives 400 naming the field", method: "POST", path: "/v1/holds", key: "k",
			body:       `{"voyageId":"00000003-0000-7000-8000-000000000002","cabins":[{"cabinClassId":"00000004-0000-7000-8000-000000000001","cabins":0}]}`,
			wantStatus: 400, wantDetail: "cabins.0.cabins: number must be at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(cmp.Or(tt.method, "GET"), tt.path, strings.NewReader(tt.body))
			if tt.body != "" {
				r.Header.Set("Content-Type", "application/json")
			}
			if tt.key != "" {
				r.Header.Set("Idempotency-Key", tt.key)
			}
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), nil).ServeHTTP(w, r)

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

// failingBody is a request body whose reading fails with err, as it does when a client is too slow or hangs up.
type failingBody struct{ err error }

func (b failingBody) Read([]byte) (int, error) { return 0, b.err }

func TestBodyThatCannotBeRead(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "too slow gives 408", err: os.ErrDeadlineExceeded, wantStatus: 408},
		{name: "ending too early gives 400", err: io.ErrUnexpectedEOF, wantStatus: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/holds", failingBody{tt.err})
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", "k")
			w := httptest.NewRecorder()
			newHandler(slog.New(slog.DiscardHandler), nil).ServeHTTP(w, r)
			if w.Code != tt.wantStatus {
				t.Errorf("got %d %s, want %d", w.Code, w.Body, tt.wantStatus)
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
