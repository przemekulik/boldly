// Unit tests for Ask (ask.go): a test server plays the running copy.

package health

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAsk(t *testing.T) {
	tests := []struct {
		name    string
		status  int // what the running copy answers
		wantErr bool
	}{
		{name: "ready gives no error", status: http.StatusOK, wantErr: false},
		{name: "not ready gives an error", status: http.StatusServiceUnavailable, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			running := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer running.Close()

			if err := Ask(running.URL + "/readyz"); (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}

func TestAskWithNothingRunningGivesAnError(t *testing.T) {
	running := httptest.NewServer(http.NotFoundHandler())
	url := running.URL + "/readyz"
	running.Close() // the address existed a moment ago, now nothing answers there

	if err := Ask(url); err == nil {
		t.Error("got no error, want one")
	}
}
