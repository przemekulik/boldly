package catalog

// Integration tests: the real service against a real Postgres (in Docker, via Testcontainers),
// with the real migrations and the real demo seed. Skipped with `go test -short`.

import (
	"context"
	"flag"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// TestMain runs once for the whole package, around all the TestXxx functions.
func TestMain(m *testing.M) {
	flag.Parse() // needed before testing.Short() can be read
	stop := testdb.Start()
	code := m.Run() // ← runs every TestXxx function in this package; 0 = all passed
	stop()
	os.Exit(code)
}

// newService gives one test a Service on its own fresh database, copied from a template.
func newService(t *testing.T, template string) (*Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t, template)
	return NewService(db.New(pool)), pool
}

// day mirrors the seed's pg_temp.d(days, time): the tests' fixed today + days, at hh:mm UTC.
func day(days int, hhmm string) time.Time {
	at, _ := time.Parse("15:04", hhmm)
	y, m, d := testdb.Today.Date()
	return time.Date(y, m, d+days, at.Hour(), at.Minute(), 0, 0, time.UTC)
}

// ts returns a timestamp and its GSD string, the pair every date in the API has.
func ts(t time.Time) (*timestamppb.Timestamp, string) { return timestamppb.New(t), gsd.Format(t) }

func TestListVoyages(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	ctx := context.Background()

	res, err := svc.ListVoyages(ctx, connect.NewRequest(&catalogv1.ListVoyagesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	// All 4 voyages fit on one page of the default size, so there is no next page.
	if res.Msg.GetNextPageToken() != "" {
		t.Errorf("got next_page_token %q, want empty", res.Msg.GetNextPageToken())
	}

	// Order: soonest departure first.
	var gotIDs []string
	for _, v := range res.Msg.GetVoyages() {
		gotIDs = append(gotIDs, v.GetId())
	}
	wantIDs := []string{
		"00000003-0000-7000-8000-000000000001", // Ostrani Bazaar Weekender, day 3
		"00000003-0000-7000-8000-000000000002", // Tau Ceti Frontier Expedition, day 14
		"00000003-0000-7000-8000-000000000003", // Antares Grand Tour, day 30
		"00000003-0000-7000-8000-000000000004", // Seravi Moonrise Pilgrimage, day 45
	}
	if diff := cmp.Diff(wantIDs, gotIDs); diff != "" {
		t.Fatalf("voyage order (-want +got):\n%s", diff)
	}

	// Content: each listed voyage must be exactly what GetVoyage returns for it.
	// (GetVoyage's content is pinned field by field in TestGetVoyage.)
	for _, listed := range res.Msg.GetVoyages() {
		got, err := svc.GetVoyage(ctx, connect.NewRequest(&catalogv1.GetVoyageRequest{Id: listed.GetId()}))
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(got.Msg.GetVoyage(), listed, protocmp.Transform()); diff != "" {
			t.Errorf("voyage %s differs between List and Get (-get +list):\n%s", listed.GetId(), diff)
		}
	}
}

func TestGetVoyage(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)

	// The whole expected message for the seed's delayed voyage, built from the seed's values.
	departs, departsGSD := ts(day(45, "09:00"))
	returns, returnsGSD := ts(day(50, "18:00"))
	arr1, arr1GSD := ts(day(46, "08:00"))
	dep1, dep1GSD := ts(day(46, "18:00"))
	arr2, arr2GSD := ts(day(48, "08:00"))
	dep2, dep2GSD := ts(day(48, "20:00"))
	seravi := &catalogv1.Voyage{
		Id:   "00000003-0000-7000-8000-000000000004",
		Name: "Seravi Moonrise Pilgrimage",
		Starship: &catalogv1.Starship{
			Id: "00000001-0000-7000-8000-000000000003", Name: "Intrepid", Registry: "BSV-7465",
		},
		DepartsAt: departs, DepartsAtGsd: departsGSD,
		ReturnsAt: returns, ReturnsAtGsd: returnsGSD,
		Status: catalogv1.VoyageStatus_VOYAGE_STATUS_DELAYED,
		Itinerary: []*catalogv1.PortCall{
			{
				Destination: &catalogv1.Destination{
					Id: "00000002-0000-7000-8000-000000000003", Name: "Antares IV", Kind: catalogv1.DestinationKind_DESTINATION_KIND_PLANET,
				},
				ArrivesAt: arr1, ArrivesAtGsd: arr1GSD, DepartsAt: dep1, DepartsAtGsd: dep1GSD,
			},
			{
				Destination: &catalogv1.Destination{
					Id: "00000002-0000-7000-8000-000000000004", Name: "Ishara", Kind: catalogv1.DestinationKind_DESTINATION_KIND_MOON,
				},
				ArrivesAt: arr2, ArrivesAtGsd: arr2GSD, DepartsAt: dep2, DepartsAtGsd: dep2GSD,
			},
		},
	}

	tests := []struct {
		name     string
		id       string
		want     *catalogv1.Voyage // checked when wantCode is 0
		wantCode connect.Code      // 0 means success
	}{
		{name: "found", id: seravi.GetId(), want: seravi},
		{name: "unknown id", id: "00000003-0000-7000-8000-000000000099", wantCode: connect.CodeNotFound},
		{name: "malformed id", id: "abc", wantCode: connect.CodeInvalidArgument},
		{name: "empty id", id: "", wantCode: connect.CodeInvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := svc.GetVoyage(context.Background(), connect.NewRequest(&catalogv1.GetVoyageRequest{Id: tt.id}))
			if tt.wantCode != 0 {
				if connect.CodeOf(err) != tt.wantCode {
					t.Fatalf("got error %v, want code %v", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			// protocmp.Transform teaches cmp how to compare protobuf messages.
			if diff := cmp.Diff(tt.want, res.Msg.GetVoyage(), protocmp.Transform()); diff != "" {
				t.Errorf("voyage (-want +got):\n%s", diff)
			}
		})
	}
}

// Edge cases the seed doesn't cover.

// Walking through the list in pages of 2 must give every voyage once, in order, in 2 pages.
func TestListVoyagesPages(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	ctx := context.Background()

	var gotIDs []string
	pages := 0
	token := "" // empty = start with the first page
	for {
		res, err := svc.ListVoyages(ctx, connect.NewRequest(&catalogv1.ListVoyagesRequest{PageSize: 2, PageToken: token}))
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, v := range res.Msg.GetVoyages() {
			gotIDs = append(gotIDs, v.GetId())
		}
		token = res.Msg.GetNextPageToken()
		if token == "" {
			break // the last page
		}
		if pages > 10 {
			t.Fatal("more than 10 pages: the next_page_token never becomes empty")
		}
	}

	if pages != 2 {
		t.Errorf("got %d pages, want 2", pages)
	}
	wantIDs := []string{
		"00000003-0000-7000-8000-000000000001",
		"00000003-0000-7000-8000-000000000002",
		"00000003-0000-7000-8000-000000000003",
		"00000003-0000-7000-8000-000000000004",
	}
	if diff := cmp.Diff(wantIDs, gotIDs); diff != "" {
		t.Errorf("voyages across pages (-want +got):\n%s", diff)
	}
}

// A page size above the maximum is reduced to the maximum (100).
// The seed has only 4 voyages, so this test adds 101 to an empty database.
func TestListVoyagesMaxPageSize(t *testing.T) {
	svc, pool := newService(t, testdb.Empty)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO starship (id, name, registry) VALUES ('00000001-0000-7000-8000-0000000000aa', 'Test Ship', 'BSV-0001');
		INSERT INTO voyage (name, starship_id, departs_at, returns_at)
		SELECT 'Voyage ' || n, '00000001-0000-7000-8000-0000000000aa', now() + n * interval '1 day', now() + n * interval '1 day' + interval '1 hour'
		FROM generate_series(1, 101) AS n;`)
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.ListVoyages(ctx, connect.NewRequest(&catalogv1.ListVoyagesRequest{PageSize: 1000}))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Msg.GetVoyages()); n != maxPageSize {
		t.Errorf("got %d voyages, want %d", n, maxPageSize)
	}
	if res.Msg.GetNextPageToken() == "" {
		t.Error("got no next_page_token, want one (voyage 101 is on the next page)")
	}
}

func TestListVoyagesInvalidRequest(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	tests := []struct {
		name string
		req  *catalogv1.ListVoyagesRequest
	}{
		{"made-up page token", &catalogv1.ListVoyagesRequest{PageToken: "not-a-real-token"}},
		{"negative page size", &catalogv1.ListVoyagesRequest{PageSize: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.ListVoyages(context.Background(), connect.NewRequest(tt.req))
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Errorf("got error %v, want code invalid_argument", err)
			}
		})
	}
}

func TestListVoyagesEmptyCatalog(t *testing.T) {
	svc, _ := newService(t, testdb.Empty)
	res, err := svc.ListVoyages(context.Background(), connect.NewRequest(&catalogv1.ListVoyagesRequest{}))
	if err != nil {
		t.Fatal(err) // an empty catalog is a normal answer, not an error
	}
	if n := len(res.Msg.GetVoyages()); n != 0 {
		t.Errorf("got %d voyages, want 0", n)
	}
}

func TestVoyageWithoutPortCalls(t *testing.T) {
	svc, pool := newService(t, testdb.Empty)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO starship (id, name, registry) VALUES ('00000001-0000-7000-8000-0000000000aa', 'Test Ship', 'BSV-0001');
		INSERT INTO voyage (id, name, starship_id, departs_at, returns_at)
		VALUES ('00000003-0000-7000-8000-0000000000aa', 'Nonstop', '00000001-0000-7000-8000-0000000000aa', now(), now() + interval '1 day');`)
	if err != nil {
		t.Fatal(err)
	}

	res, err := svc.GetVoyage(ctx, connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-0000000000aa"}))
	if err != nil {
		t.Fatal(err)
	}
	v := res.Msg.GetVoyage()
	if len(v.GetItinerary()) != 0 {
		t.Errorf("got %d port calls, want none", len(v.GetItinerary()))
	}
	// Status was left to the column default ('scheduled').
	if v.GetStatus() != catalogv1.VoyageStatus_VOYAGE_STATUS_SCHEDULED {
		t.Errorf("status = %v, want SCHEDULED", v.GetStatus())
	}
}

// When the database fails, callers get a generic "internal error",
// never the database's own error message (it can reveal details about our system).
func TestDatabaseFailureIsHidden(t *testing.T) {
	// a working service with its own database.
	svc, pool := newService(t, testdb.Seeded)

	// break the database on purpose. Closing this test's pool only affects this test.
	pool.Close()

	// The two calls to try, each returning only its error.
	calls := map[string]func() error{
		"ListVoyages": func() error {
			_, err := svc.ListVoyages(context.Background(), connect.NewRequest(&catalogv1.ListVoyagesRequest{}))
			return err
		},
		"GetVoyage": func() error {
			_, err := svc.GetVoyage(context.Background(), connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000004"}))
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			// call the service as normal.
			err := call()
			// check the answer. fail the test if
			want := "internal: internal error"
			if err == nil { // the call didn't return an error at all, or
				t.Fatal("got no error, want an internal error")
			}
			if connect.CodeOf(err) != connect.CodeInternal { // the error code is not connect.CodeInternal, or
				t.Errorf("got error code %v, want %v", connect.CodeOf(err), connect.CodeInternal)
			}
			if err.Error() != want { // the error text is not exactly "internal: internal error".
				t.Errorf("got error text %q, want %q", err.Error(), want)
			}
		})
	}
}
