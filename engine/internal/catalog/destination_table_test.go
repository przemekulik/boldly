// Test for the rules the database keeps by itself about a destination's environment (migration 00019).

package catalog

import (
	"testing"

	"github.com/przemekulik/boldly/engine/internal/testdb"
)

func TestAddingDestination(t *testing.T) {
	tests := []struct {
		name       string
		gravity    float64
		atmosphere string
		wantOK     bool
	}{
		{"known atmosphere is accepted", 1, "thin_oxygen", true},
		{"no gravity at all is accepted", 0, "oxygen", true},
		{"unknown atmosphere is refused", 1, "soup", false},
		{"gravity below 0 is refused", -1, "oxygen", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := testdb.New(t, testdb.Empty)
			_, err := testdb.Owner(t, pool).Exec(t.Context(), `
				INSERT INTO destination (name, kind, gravity, atmosphere, description)
				VALUES ('Test Moon', 'moon', $1, $2, '{"en": "For tests"}')`, tt.gravity, tt.atmosphere)
			if (err == nil) != tt.wantOK {
				t.Errorf("got error %v, want accepted: %v", err, tt.wantOK)
			}
		})
	}
}
