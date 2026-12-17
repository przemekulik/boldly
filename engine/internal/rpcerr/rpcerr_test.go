// Unit tests for Hide and Reject (rpcerr.go): the answer the client gets and the log line we keep.

package rpcerr

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"connectrpc.com/connect"
)

// logLine decodes the only line written to log.
func logLine(t *testing.T, log *strings.Builder) map[string]any {
	t.Helper()
	var line map[string]any
	if err := json.Unmarshal([]byte(log.String()), &line); err != nil {
		t.Fatalf("want one JSON log line, got %q: %v", log.String(), err)
	}
	return line
}

func TestHideGivesInternalAndLogsTheRealError(t *testing.T) {
	var log strings.Builder
	err := New(slog.New(slog.NewJSONHandler(&log, nil))).Hide(t.Context(), errors.New("dial tcp 10.0.0.5:5432: refused"))

	if connect.CodeOf(err) != connect.CodeInternal || strings.Contains(err.Error(), "10.0.0.5") {
		t.Errorf("client got %v, want internal without details", err)
	}
	line := logLine(t, &log)
	if line["kind"] != "app" || line["error"] != "dial tcp 10.0.0.5:5432: refused" {
		t.Errorf("got log line %v, want kind app with the real error", line)
	}
}

func TestRejectGivesInvalidArgumentAndLogsOnlyTheReason(t *testing.T) {
	var log strings.Builder
	err := New(slog.New(slog.NewJSONHandler(&log, nil))).Reject(t.Context(), "id is not a UUID", errors.New(`voyage id "bob@example.com" is not a UUID`))

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("client got %v, want invalid argument", err)
	}
	line := logLine(t, &log)
	if line["kind"] != "security" || line["event"] != "input.rejected" || line["reason"] != "id is not a UUID" {
		t.Errorf("got log line %v, want a security input.rejected line with the reason", line)
	}
	if strings.Contains(log.String(), "bob@example.com") {
		t.Error("the client's value is in our log")
	}
}

func TestRejectCallerGivesUnauthenticatedAndLogsTheReason(t *testing.T) {
	var log strings.Builder
	err := New(slog.New(slog.NewJSONHandler(&log, nil))).RejectCaller(t.Context(), "no caller", errors.New("caller unknown"))

	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("client got %v, want unauthenticated", err)
	}
	line := logLine(t, &log)
	if line["kind"] != "security" || line["event"] != "input.rejected" || line["reason"] != "no caller" {
		t.Errorf("got log line %v, want kind security, event input.rejected, reason no caller", line)
	}
}
