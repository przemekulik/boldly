// Unit tests for readPlaceHold (place_hold_input.go): which requests pass and the clean input they give.

package inventory

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// request builds a PlaceHold request for the Cygnus X-1 voyage, in EUR, with key "key-1" and the given claims.
func request(claims ...*inventoryv1.CabinClaim) *inventoryv1.PlaceHoldRequest {
	return &inventoryv1.PlaceHoldRequest{
		VoyageId: tauCeti, Cabins: claims, Currency: pricingv1.Currency_CURRENCY_EUR, IdempotencyKey: "key-1",
	}
}

func TestReadPlaceHoldGivesLowercaseIDsAndClaimsSortedByClass(t *testing.T) {
	req := request(
		&inventoryv1.CabinClaim{CabinClassId: flagSuite, Cabins: 1},
		&inventoryv1.CabinClaim{CabinClassId: strings.ToUpper(berth), Cabins: 2},
	)
	req.VoyageId = strings.ToUpper(tauCeti)

	got, err := readPlaceHold(req)
	if err != nil {
		t.Fatal(err)
	}
	want := holdInput{
		voyageID: tauCeti, claims: []claim{{berth, 2}, {flagSuite, 1}}, treks: []trekClaim{}, currency: "EUR", key: "key-1",
	}
	// cmp.AllowUnexported: cmp compares lowercase (unexported) fields only when told to.
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(holdInput{}, claim{}, trekClaim{})); diff != "" {
		t.Errorf("input differs (-want +got):\n%s", diff)
	}
}

func TestReadPlaceHoldGivesTreksSortedByID(t *testing.T) {
	req := request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 1})
	req.Treks = []*inventoryv1.TrekClaim{{TrekId: observatory, Places: 1}, {TrekId: spacewalk, Places: 2}}

	got, err := readPlaceHold(req)
	if err != nil {
		t.Fatal(err)
	}
	want := []trekClaim{{spacewalk, 2}, {observatory, 1}}
	if !slices.Equal(got.treks, want) {
		t.Errorf("got %v, want %v", got.treks, want)
	}
}

// request2Berths asks for 2 Berths and the given treks.
func request2Berths(treks ...*inventoryv1.TrekClaim) *inventoryv1.PlaceHoldRequest {
	req := request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 2})
	req.Treks = treks
	return req
}

func TestReadPlaceHoldRefusals(t *testing.T) {
	berth2 := &inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 2}
	// with gives a good request after change made one thing in it wrong.
	with := func(change func(*inventoryv1.PlaceHoldRequest)) *inventoryv1.PlaceHoldRequest {
		req := request(berth2)
		change(req)
		return req
	}
	tests := []struct {
		name string
		req  *inventoryv1.PlaceHoldRequest
	}{
		{"voyage id that isn't a UUID is refused", with(func(r *inventoryv1.PlaceHoldRequest) { r.VoyageId = "tau-ceti" })},
		{"no cabins is refused", request()},
		{"cabin class id that isn't a UUID is refused", request(&inventoryv1.CabinClaim{CabinClassId: "berth", Cabins: 1})},
		{"0 cabins of a class is refused", request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 0})},
		{"negative cabins of a class is refused", request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: -1})},
		{"the same class twice is refused", request(berth2,
			&inventoryv1.CabinClaim{CabinClassId: strings.ToUpper(berth), Cabins: 1})},
		{"trek id that isn't a UUID is refused", request2Berths(&inventoryv1.TrekClaim{TrekId: "spacewalk", Places: 1})},
		{"0 places on a trek is refused", request2Berths(&inventoryv1.TrekClaim{TrekId: spacewalk, Places: 0})},
		{"the same trek twice is refused", request2Berths(
			&inventoryv1.TrekClaim{TrekId: spacewalk, Places: 1}, &inventoryv1.TrekClaim{TrekId: spacewalk, Places: 1})},
		{"no currency is refused", with(func(r *inventoryv1.PlaceHoldRequest) { r.Currency = 0 })},
		{"unknown currency is refused", with(func(r *inventoryv1.PlaceHoldRequest) { r.Currency = 99 })},
		{"no key is refused", with(func(r *inventoryv1.PlaceHoldRequest) { r.IdempotencyKey = "" })},
		{"key of 256 characters is refused", with(func(r *inventoryv1.PlaceHoldRequest) {
			r.IdempotencyKey = strings.Repeat("k", 256)
		})},
		{"key with character 0 is refused", with(func(r *inventoryv1.PlaceHoldRequest) { r.IdempotencyKey = "k\x00" })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := readPlaceHold(tt.req); err == nil {
				t.Error("got no error, want the request refused")
			}
		})
	}
}

func TestReadPlaceHoldCountsKeyLengthInCharacters(t *testing.T) {
	// 255 characters of 2 bytes each: 510 bytes, but within the limit, as Postgres counts it.
	req := request(&inventoryv1.CabinClaim{CabinClassId: berth, Cabins: 1})
	req.IdempotencyKey = strings.Repeat("é", 255)
	if _, err := readPlaceHold(req); err != nil {
		t.Errorf("got %v, want a 255-character key accepted", err)
	}
}
