// Unit tests for Ready (ready.go). No Docker needed: each test hands in a small fake check.

package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// askReady sends GET /readyz to Ready(check) and returns the status and body.
func askReady(t *testing.T, check func(context.Context) error) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	Ready(check).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	return w.Code, w.Body.String()
}

func TestReady(t *testing.T) {
	tests := []struct {
		name       string
		check      func(context.Context) error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "no check gives ready",
			check:      nil,
			wantStatus: http.StatusOK,
			wantBody:   "ready\n",
		},
		{
			name:       "check passing gives ready",
			check:      func(context.Context) error { return nil },
			wantStatus: http.StatusOK,
			wantBody:   "ready\n",
		},
		{
			name:       "check failing gives not ready without the error",
			check:      func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432: refused") },
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "not ready\n",
		},
		{
			// The fake check waits until its ctx ends, as pool.Ping does when Postgres doesn't answer.
			name: "check too slow gives not ready",
			check: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "not ready\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			status, body := askReady(t, tt.check)
			if status != tt.wantStatus || body != tt.wantBody {
				t.Errorf("got %d %q, want %d %q", status, body, tt.wantStatus, tt.wantBody)
			}
			if took := time.Since(start); took > 2*checkTimeout {
				t.Errorf("took %v, want at most about %v", took, checkTimeout)
			}
		})
	}
}
