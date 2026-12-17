// Unit test for Live (live.go).

package health

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLiveGivesAlive(t *testing.T) {
	w := httptest.NewRecorder()
	Live().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/livez", nil))

	if w.Code != http.StatusOK || w.Body.String() != "alive\n" {
		t.Errorf("got %d %q, want 200 %q", w.Code, w.Body.String(), "alive\n")
	}
}
