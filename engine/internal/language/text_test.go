// Tests for text.go.

package language

import "testing"

func TestTextIn(t *testing.T) {
	both := Text{"en": "Flag Suite", "pl": "Apartament flagowy"}
	tests := []struct {
		name string
		text Text
		code string
		want string
	}{
		{"translated text gives the translation", both, "pl", "Apartament flagowy"},
		{"English gives the English text", both, "en", "Flag Suite"},
		{"missing translation gives the English text", Text{"en": "Flag Suite"}, "pl", "Flag Suite"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.text.In(tt.code); got != tt.want {
				t.Errorf("In(%q) = %q, want %q", tt.code, got, tt.want)
			}
		})
	}
}
