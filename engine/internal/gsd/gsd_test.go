// Unit tests for Format (gsd.go).

package gsd

import (
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	cet := time.FixedZone("CET", 60*60)
	tests := []struct {
		name string
		in   time.Time
		want string
	}{
		{"start of year gives .000", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "3027.000"},
		{"mid year gives .500", time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC), "3026.500"},
		{"19 November gives .882", time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC), "3026.882"},
		{"last second gives .999, never rounds up", time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC), "3026.999"},
		{"leap year counts 366 days", time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC), "3028.163"}, // 60/366; 365 days would give .164
		{"other time zones are converted to UTC", time.Date(2027, 1, 1, 0, 30, 0, 0, cet), "3026.999"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Format(tc.in); got != tc.want {
				t.Errorf("Format(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
