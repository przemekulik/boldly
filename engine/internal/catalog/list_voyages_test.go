// Integration tests for ListVoyages, against a test database.

package catalog

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

func TestListVoyages(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	ctx := t.Context()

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
		"00000003-0000-7000-8000-000000000002", // Cygnus X-1 Expedition, day 14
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

// Walking through the list in pages of 2 must give every voyage once, in order, in 2 pages.
func TestListVoyagesPages(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	ctx := t.Context()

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
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO starship (id, name, registry, description)
		VALUES ('00000001-0000-7000-8000-0000000000aa', 'Test Ship', 'BSV-0001', '{"en": "For tests"}');
		INSERT INTO destination (id, name, kind, gravity, atmosphere, description)
		VALUES ('00000002-0000-7000-8000-0000000000aa', 'Test Dock', 'station', 1, 'oxygen', '{"en": "For tests"}');
		INSERT INTO voyage (name, description, starship_id, departs_at, returns_at, departs_from_id, returns_to_id)
		SELECT jsonb_build_object('en', 'Voyage ' || n), '{"en": "For tests"}',
			'00000001-0000-7000-8000-0000000000aa', now() + n * interval '1 day', now() + n * interval '1 day' + interval '1 hour',
			'00000002-0000-7000-8000-0000000000aa', '00000002-0000-7000-8000-0000000000aa'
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
		{"made-up page token gives invalid_argument", &catalogv1.ListVoyagesRequest{PageToken: "not-a-real-token"}},
		{"negative page size gives invalid_argument", &catalogv1.ListVoyagesRequest{PageSize: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.ListVoyages(t.Context(), connect.NewRequest(tt.req))
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Errorf("got error %v, want code invalid_argument", err)
			}
		})
	}
}

func TestListVoyagesEmptyCatalog(t *testing.T) {
	svc, _ := newService(t, testdb.Empty)
	res, err := svc.ListVoyages(t.Context(), connect.NewRequest(&catalogv1.ListVoyagesRequest{}))
	if err != nil {
		t.Fatal(err) // an empty catalog is a normal answer, not an error
	}
	if n := len(res.Msg.GetVoyages()); n != 0 {
		t.Errorf("got %d voyages, want 0", n)
	}
}
