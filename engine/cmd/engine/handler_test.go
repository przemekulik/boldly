// Functional tests for the router (handler.go): a test server gets real HTTP requests
// with JSON, the way a client such as curl sends them.

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

// The parts of a JSON answer that these tests look at. Go fills a field
// when the JSON has a key with the same name (upper/lower case is ignored).
type voyageJSON struct {
	Name   string
	Status string
}

type answer struct {
	Voyage  voyageJSON   // in a GetVoyage answer
	Voyages []voyageJSON // in a ListVoyages answer
	Code    string       // in an error answer, e.g. "not_found"

	NextPageToken string // in a ListVoyages answer; empty on the last page
}

func TestCatalogOverHTTP(t *testing.T) {
	// A test server with the real router and a fresh copy of the demo database.
	// httptest picks a free port; server.URL is its address, e.g. http://127.0.0.1:53127.
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, discard))
	defer server.Close()

	tests := []struct {
		name       string
		method     string // the part of the address after the service name
		body       string // the JSON the client sends
		wantStatus int    // the HTTP status number the client should get
		want       answer
	}{
		{
			name:       "list voyages gives all 4 on one page",
			method:     "ListVoyages",
			body:       `{}`,
			wantStatus: http.StatusOK, // 200
			want: answer{Voyages: []voyageJSON{
				{"Ostrani Bazaar Weekender", "VOYAGE_STATUS_SCHEDULED"},
				{"Tau Ceti Frontier Expedition", "VOYAGE_STATUS_SCHEDULED"},
				{"Antares Grand Tour: Kharrak Clanlands", "VOYAGE_STATUS_SCHEDULED"},
				{"Seravi Moonrise Pilgrimage", "VOYAGE_STATUS_DELAYED"},
			}},
		},
		{
			name:       "existing voyage gives 200",
			method:     "GetVoyage",
			body:       `{"id": "00000003-0000-7000-8000-000000000004"}`,
			wantStatus: http.StatusOK, // 200
			want:       answer{Voyage: voyageJSON{"Seravi Moonrise Pilgrimage", "VOYAGE_STATUS_DELAYED"}},
		},
		{
			name:       "unknown voyage gives 404 not_found",
			method:     "GetVoyage",
			body:       `{"id": "00000003-0000-7000-8000-000000000099"}`,
			wantStatus: http.StatusNotFound, // 404
			want:       answer{Code: "not_found"},
		},
		{
			name:       "request over 1 MB gives 429 resource_exhausted", // the status Connect has for it
			method:     "GetVoyage",
			body:       strings.Repeat(" ", maxRequestBytes) + `{}`,
			wantStatus: http.StatusTooManyRequests,
			want:       answer{Code: "resource_exhausted"},
		},
		{
			name:       "malformed voyage id gives 400 invalid_argument",
			method:     "GetVoyage",
			body:       `{"id": "abc"}`,
			wantStatus: http.StatusBadRequest, // 400
			want:       answer{Code: "invalid_argument"},
		},
		{
			name:       "negative page size gives 400 invalid_argument",
			method:     "ListVoyages",
			body:       `{"pageSize": -1}`,
			wantStatus: http.StatusBadRequest, // 400
			want:       answer{Code: "invalid_argument"},
		},
		{
			name:       "made-up page token gives 400 invalid_argument",
			method:     "ListVoyages",
			body:       `{"pageToken": "not-a-real-token"}`,
			wantStatus: http.StatusBadRequest, // 400
			want:       answer{Code: "invalid_argument"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, got := post(t, server.URL+service+tt.method, tt.body)
			if status != tt.wantStatus {
				t.Errorf("got HTTP status %d, want %d", status, tt.wantStatus)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("answer (-want +got):\n%s", diff)
			}
		})
	}
}

// A client walking through the voyage list in pages of 2, passing each
// nextPageToken back, must get every voyage once, in order, in 2 pages.
func TestCatalogPagesOverHTTP(t *testing.T) {
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, discard))
	defer server.Close()

	wantNames := []string{
		"Ostrani Bazaar Weekender",
		"Tau Ceti Frontier Expedition",
		"Antares Grand Tour: Kharrak Clanlands",
		"Seravi Moonrise Pilgrimage",
	}

	var gotNames []string
	pages := 0
	body := `{"pageSize": 2}` // the first page: no pageToken
	for {
		status, got := post(t, server.URL+service+"ListVoyages", body)
		if status != http.StatusOK {
			t.Fatalf("page %d: got HTTP status %d, want 200 (%+v)", pages+1, status, got)
		}
		pages++
		for _, v := range got.Voyages {
			gotNames = append(gotNames, v.Name)
		}
		if got.NextPageToken == "" {
			break // the last page
		}
		// Safety stop: every page holds at least one voyage, so there can't be more pages than voyages.
		if pages > len(wantNames) {
			t.Fatal("more pages than voyages: nextPageToken never becomes empty")
		}
		body = fmt.Sprintf(`{"pageSize": 2, "pageToken": %q}`, got.NextPageToken)
	}

	if pages != 2 {
		t.Errorf("got %d pages, want 2", pages)
	}
	if diff := cmp.Diff(wantNames, gotNames); diff != "" {
		t.Errorf("voyages across pages (-want +got):\n%s", diff)
	}
}

// A request to an address the router doesn't know must get 404, not reach any code.
func TestUnknownAddress(t *testing.T) {
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, discard))
	defer server.Close()

	res, err := http.Post(server.URL+"/no/such/address", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("got HTTP status %d, want 404", res.StatusCode)
	}
}

// The router serves InventoryService too: the Tau Ceti Frontier Expedition's ship has 3 cabin classes.
func TestInventoryOverHTTP(t *testing.T) {
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, discard))
	defer server.Close()

	res, err := http.Post(server.URL+"/boldly.inventory.v1.InventoryService/GetVoyageAvailability", "application/json",
		strings.NewReader(`{"voyageId": "00000003-0000-7000-8000-000000000002"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got struct{ CabinClasses []struct{ CabinsLeft int } }
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || len(got.CabinClasses) != 3 {
		t.Errorf("got HTTP status %d with %d cabin classes, want 200 with 3", res.StatusCode, len(got.CabinClasses))
	}
}

// The router serves PricingService too: a voyage that doesn't exist gives the service's own "not_found" (an unknown
// address also gives 404, but without that code).
func TestPricingOverHTTP(t *testing.T) {
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, discard))
	defer server.Close()

	status, got := post(t, server.URL+"/boldly.pricing.v1.PricingService/GetVoyagePrices",
		`{"voyageId": "00000003-0000-7000-8000-000000000099"}`)
	if status != http.StatusNotFound || got.Code != "not_found" {
		t.Errorf("got HTTP status %d, code %q; want 404 not_found", status, got.Code)
	}
}

// The router serves BookingService too: without a customer, ConfirmHold itself answers 401 (an unknown address: 404).
func TestBookingOverHTTP(t *testing.T) {
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, discard))
	defer server.Close()

	status, got := post(t, server.URL+"/boldly.booking.v1.BookingService/ConfirmHold", `{}`)
	if status != http.StatusUnauthorized || got.Code != "unauthenticated" {
		t.Errorf("got HTTP status %d, code %q; want 401 unauthenticated", status, got.Code)
	}
}

// /readyz runs the real check, pool.Ping, against the test database: Postgres answers, so the engine is ready. It
// writes no log line (ADR 0015 rule 5).
func TestReadyWhenPostgresAnswersGivesReadyAndNoLogLine(t *testing.T) {
	var log strings.Builder
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded), 15*time.Minute, slog.New(slog.NewJSONHandler(&log, nil))))
	defer server.Close()

	res, err := http.Get(server.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("got HTTP status %d, want 200", res.StatusCode)
	}
	if log.Len() != 0 {
		t.Errorf("got log lines, want none:\n%s", log.String())
	}
}

// --- Helpers ---

// post sends a JSON request, like curl does, and returns the HTTP status and the decoded answer.
func post(t *testing.T, url, body string) (int, answer) {
	t.Helper()
	res, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var got answer
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("answer is not JSON: %v\n%s", err, raw)
	}
	return res.StatusCode, got
}
