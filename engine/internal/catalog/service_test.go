// Integration tests for the pieces in service.go that all calls share.

package catalog

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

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
