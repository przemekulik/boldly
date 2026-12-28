// Tests for choose.go.

package language

import "testing"

func TestChoose(t *testing.T) {
	tests := []struct {
		name           string
		acceptLanguage string
		want           string
	}{
		{"plain code gives that language", "pl", "pl"},
		{"browser's list with a regional form gives the language", "pl-PL,pl;q=0.9,en-US;q=0.8,en;q=0.7", "pl"},
		{"most wanted language wins, whatever the order", "en;q=0.5,pl;q=0.9", "pl"},
		{"unknown first wish gives the next one we have", "de,pl;q=0.5", "pl"},
		{"language refused with q=0 is not chosen", "pl;q=0", "en"},
		{"unknown language gives English", "de", "en"},
		{"language close to Polish, but not Polish, gives English", "cs", "en"},
		{"any language (*) gives English", "*", "en"},
		{"no list gives English", "", "en"},
		{"unreadable list gives English", "pl;q=much;;,", "en"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Choose(tt.acceptLanguage); got != tt.want {
				t.Errorf("Choose(%q) = %q, want %q", tt.acceptLanguage, got, tt.want)
			}
		})
	}
}
