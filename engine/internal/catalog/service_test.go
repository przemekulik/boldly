// Integration tests for the pieces in service.go that all calls share.

package catalog

import (
	"bytes"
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
			_, err := svc.ListVoyages(t.Context(), connect.NewRequest(&catalogv1.ListVoyagesRequest{}))
			return err
		},
		"GetVoyage": func() error {
			_, err := svc.GetVoyage(t.Context(), connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000004"}))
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

// Input the engine refuses gives one security line (ADR 0007, input.rejected) with a fixed reason and without the
// client's value; a valid but unknown id is a normal "not found", not a security event.
func TestRejectedInputIsLogged(t *testing.T) {
	var logs bytes.Buffer
	svc := NewService(db.New(testdb.New(t, testdb.Seeded)), slog.New(slog.NewJSONHandler(&logs, nil)))

	tests := []struct {
		name        string
		call        func() error
		clientValue string // the value the client sent, which must not appear in the log; empty means not checked
		wantReason  string // empty means: no security line at all
	}{
		{
			name: "malformed id is rejected and logged",
			call: func() error {
				_, err := svc.GetVoyage(t.Context(), connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "made-up-id-4711"}))
				return err
			},
			clientValue: "made-up-id-4711",
			wantReason:  "id is not a UUID",
		},
		{
			name: "negative page size is rejected and logged",
			call: func() error {
				_, err := svc.ListVoyages(t.Context(), connect.NewRequest(&catalogv1.ListVoyagesRequest{PageSize: -1}))
				return err
			},
			wantReason: "page_size is negative",
		},
		{
			name: "made-up page token is rejected and logged",
			call: func() error {
				_, err := svc.ListVoyages(t.Context(), connect.NewRequest(&catalogv1.ListVoyagesRequest{PageToken: "made-up-token-4711"}))
				return err
			},
			clientValue: "made-up-token-4711",
			wantReason:  "page_token is not valid",
		},
		{
			name: "unknown id is not a security event",
			call: func() error {
				_, err := svc.GetVoyage(t.Context(), connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000099"}))
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs.Reset() // keep only this call's log lines
			err := tt.call()

			if tt.wantReason == "" {
				if logs.Len() != 0 {
					t.Errorf("got log %q, want no line", logs.String())
				}
				return
			}
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Errorf("got error %v, want code invalid_argument", err)
			}
			var line map[string]any
			if err := json.Unmarshal(logs.Bytes(), &line); err != nil { // fails if there are 0 or 2+ lines
				t.Fatalf("got log %q, want exactly one JSON line", logs.String())
			}
			for key, want := range map[string]string{
				"level": "WARN", "kind": "security", "event": "input.rejected", "reason": tt.wantReason,
			} {
				if line[key] != want {
					t.Errorf("got %s %v, want %q", key, line[key], want)
				}
			}
			if tt.clientValue != "" && bytes.Contains(logs.Bytes(), []byte(tt.clientValue)) {
				t.Errorf("the client's value %q appears in the log: %s", tt.clientValue, logs.String())
			}
		})
	}
}
