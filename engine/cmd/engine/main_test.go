package main

// Server tests: start a test server with the real router (newHandler) and send it
// real HTTP requests with JSON, the way a client such as curl does.

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

func TestMain(m *testing.M) {
	flag.Parse()
	stop := testdb.Start()
	code := m.Run()
	stop()
	os.Exit(code)
}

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

const service = "/boldly.catalog.v1.CatalogService/"

func TestCatalogOverHTTP(t *testing.T) {
	// A test server with the real router and a fresh copy of the demo database.
	// httptest picks a free port; server.URL is its address, e.g. http://127.0.0.1:53127.
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded)))
	defer server.Close()

	tests := []struct {
		name       string
		method     string // the part of the address after the service name
		body       string // the JSON the client sends
		wantStatus int    // the HTTP status number the client should get
		want       answer
	}{
		{
			name:       "list voyages",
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
			name:       "get voyage",
			method:     "GetVoyage",
			body:       `{"id": "00000003-0000-7000-8000-000000000004"}`,
			wantStatus: http.StatusOK, // 200
			want:       answer{Voyage: voyageJSON{"Seravi Moonrise Pilgrimage", "VOYAGE_STATUS_DELAYED"}},
		},
		{
			name:       "get unknown voyage",
			method:     "GetVoyage",
			body:       `{"id": "00000003-0000-7000-8000-000000000099"}`,
			wantStatus: http.StatusNotFound, // 404
			want:       answer{Code: "not_found"},
		},
		{
			name:       "get voyage with malformed id",
			method:     "GetVoyage",
			body:       `{"id": "abc"}`,
			wantStatus: http.StatusBadRequest, // 400
			want:       answer{Code: "invalid_argument"},
		},
		{
			name:       "list voyages with a negative page size",
			method:     "ListVoyages",
			body:       `{"pageSize": -1}`,
			wantStatus: http.StatusBadRequest, // 400
			want:       answer{Code: "invalid_argument"},
		},
		{
			name:       "list voyages with a made-up page token",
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
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded)))
	defer server.Close()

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
		if pages > 10 {
			t.Fatal("more than 10 pages: nextPageToken never becomes empty")
		}
		body = fmt.Sprintf(`{"pageSize": 2, "pageToken": %q}`, got.NextPageToken)
	}

	if pages != 2 {
		t.Errorf("got %d pages, want 2", pages)
	}
	wantNames := []string{
		"Ostrani Bazaar Weekender",
		"Tau Ceti Frontier Expedition",
		"Antares Grand Tour: Kharrak Clanlands",
		"Seravi Moonrise Pilgrimage",
	}
	if diff := cmp.Diff(wantNames, gotNames); diff != "" {
		t.Errorf("voyages across pages (-want +got):\n%s", diff)
	}
}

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

// A request to an address the router doesn't know must get 404, not reach any code.
func TestUnknownAddress(t *testing.T) {
	server := httptest.NewServer(newHandler(testdb.New(t, testdb.Seeded)))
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

// run must start the engine, and when told to stop, finish within a few seconds without an error.
func TestRunStopsCleanly(t *testing.T) {
	// t.Setenv sets a setting for this test only, and restores it afterwards.
	t.Setenv("DATABASE_URL", testdb.URL(t, testdb.Seeded))
	port := freePort(t)
	t.Setenv("ENGINE_PORT", port)

	// stop flips ctx to "stop": for run, the same as Ctrl+C.
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx) }() // run the engine in the background

	// Wait until the engine answers a request, so we know it really started.
	waitUntilServing(t, "http://127.0.0.1:"+port+service+"ListVoyages")

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned an error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop within 5 seconds")
	}
	// After this test, testdb deletes the test database. That fails if run left a
	// database connection open, so it also checks shutdown step 3.
}

// run must return an error (not start, and not crash) when DATABASE_URL is empty.
func TestRunWithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	err := run(context.Background())
	if err == nil {
		t.Fatal("run did not return an error when DATABASE_URL is empty")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL is not set") {
		t.Fatalf("run returned the wrong error: %v", err)
	}
}

// freePort asks the operating system for a port that nothing is using.
func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0") // port 0 means "any free port"
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// waitUntilServing retries a request until it gets HTTP 200, for at most 5 seconds.
func waitUntilServing(t *testing.T, url string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Post(url, "application/json", strings.NewReader(`{}`))
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("engine did not answer %s within 5 seconds", url)
}
