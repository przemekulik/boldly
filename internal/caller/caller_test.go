// Tests for FromHeader (caller.go): which headers give a caller and which are refused.

package caller

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

const elena = "00000005-0000-7000-8000-000000000001"

// header builds call headers from name/value pairs.
func header(pairs ...string) http.Header {
	h := http.Header{}
	for i := 0; i < len(pairs); i += 2 {
		h.Set(pairs[i], pairs[i+1])
	}
	return h
}

func TestFromHeaderWithCustomerAndViaGivesBoth(t *testing.T) {
	got, err := FromHeader(header(CustomerHeader, elena, ViaHeader, ViaREST))
	if err != nil || got != (Caller{CustomerID: elena, Via: ViaREST}) {
		t.Errorf("got %+v, %v; want elena via rest", got, err)
	}
}

func TestFromHeaderWithoutViaGivesDirect(t *testing.T) {
	got, err := FromHeader(header(CustomerHeader, elena))
	if err != nil || got.Via != ViaDirect {
		t.Errorf("got %+v, %v; want via direct", got, err)
	}
}

func TestFromHeaderWithUppercaseUUIDGivesLowercase(t *testing.T) {
	got, err := FromHeader(header(CustomerHeader, "00000005-0000-7000-8000-00000000000A"))
	if err != nil || got.CustomerID != "00000005-0000-7000-8000-00000000000a" {
		t.Errorf("got %+v, %v; want the lowercase form", got, err)
	}
}

func TestFromHeaderRefusals(t *testing.T) {
	tests := []struct {
		name string
		h    http.Header
	}{
		{"no customer gives no caller", header(ViaHeader, ViaREST)},
		{"customer not a UUID gives no caller", header(CustomerHeader, "elena@example.com")},
		{"unknown via gives no caller", header(CustomerHeader, elena, ViaHeader, "fax")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FromHeader(tt.h)
			if !errors.Is(err, ErrNoCaller) || got != (Caller{}) {
				t.Errorf("got %+v, %v; want ErrNoCaller and an empty caller", got, err)
			}
		})
	}
}

func TestFromHeaderNeverRepeatsTheCustomerValue(t *testing.T) {
	_, err := FromHeader(header(CustomerHeader, "elena@example.com"))
	if err == nil || strings.Contains(err.Error(), "elena@example.com") {
		t.Errorf("got %v, want an error without the caller's value", err)
	}
}
