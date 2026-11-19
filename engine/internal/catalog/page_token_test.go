// Unit tests for the page token (page_token.go). No database needed, so they also run in task test:quick.

package catalog

import (
	"encoding/base64"
	"testing"
	"time"
)

// A position turned into a token and back must come out unchanged.
func TestPageTokenRoundTrip(t *testing.T) {
	want := pagePosition{
		departsAt: time.Date(2030, time.January, 4, 9, 0, 0, 123456000, time.UTC), // with microseconds, like Postgres
		id:        "00000003-0000-7000-8000-000000000001",
	}
	got, err := decodePageToken(encodePageToken(want))
	if err != nil {
		t.Fatal(err)
	}
	if !got.departsAt.Equal(want.departsAt) || got.id != want.id {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDecodePageToken(t *testing.T) {
	b64 := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	tests := []struct {
		name    string
		token   string
		wantErr bool
	}{
		{"empty token gives the first page", "", false},
		{"not base64 is rejected", "%%%", true},
		{"no separator is rejected", b64("2030-01-04T09:00:00Z"), true},
		{"bad time is rejected", b64("yesterday|00000003-0000-7000-8000-000000000001"), true},
		{"bad id is rejected", b64("2030-01-04T09:00:00Z|abc"), true},
		{"valid token is accepted", b64("2030-01-04T09:00:00Z|00000003-0000-7000-8000-000000000001"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodePageToken(tt.token)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}
