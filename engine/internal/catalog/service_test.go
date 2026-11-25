// Integration tests for the pieces in service.go that all calls share.

package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// When the database fails, callers get a generic "internal error",
// never the database's own error message (it can reveal details about our system).
// The real error goes into one ERROR log line instead, for us.
func TestDatabaseFailureIsHidden(t *testing.T) {
	// a working service with its own database, logging into logs.
	var logs bytes.Buffer
	pool := testdb.New(t, testdb.Seeded)
	svc := NewService(db.New(pool), slog.New(slog.NewJSONHandler(&logs, nil)))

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
			logs.Reset() // keep only this call's log lines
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

			// check the log: exactly one JSON line, at ERROR, with the fixed msg and the real error in its own field.
			var line map[string]any
			if err := json.Unmarshal(logs.Bytes(), &line); err != nil { // fails if there are 0 or 2+ lines
				t.Fatalf("got log %q, want exactly one JSON line", logs.String())
			}
			if line["level"] != "ERROR" || line["msg"] != "request failed" {
				t.Errorf("got level %v msg %v, want ERROR \"request failed\"", line["level"], line["msg"])
			}
			if e, _ := line["error"].(string); e == "" {
				t.Errorf("got no error field in %v, want the database's error", line)
			}
		})
	}
}
