// Unit tests for readConfirmHold (confirm_hold_input.go): which requests pass and the clean input they give.

package booking

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

const someHold = "0193a000-0000-7000-8000-00000000000a"

// person is a traveller in a request; without family, the family name is left out.
func person(given string, family ...string) *bookingv1.Traveller {
	t := &bookingv1.Traveller{GivenName: given}
	if len(family) > 0 {
		t.FamilyName = &family[0]
	}
	return t
}

// request builds a ConfirmHold request for someHold with key "key-1" and the given travellers.
func request(travellers ...*bookingv1.Traveller) *bookingv1.ConfirmHoldRequest {
	return &bookingv1.ConfirmHoldRequest{HoldId: someHold, Travellers: travellers, IdempotencyKey: "key-1"}
}

func TestReadConfirmHoldGivesCleanInputInTheGivenOrder(t *testing.T) {
	req := request(person(" Elena ", "Marsh"), person("Oru"), person("Zoë", "van der Berg"))
	req.HoldId = strings.ToUpper(someHold)

	got, err := readConfirmHold(req)
	if err != nil {
		t.Fatal(err)
	}
	want := confirmInput{holdID: someHold, key: "key-1", travellers: []traveller{
		{givenName: "Elena", familyName: "Marsh"},
		{givenName: "Oru"},
		{givenName: "Zoë", familyName: "van der Berg"},
	}}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(confirmInput{}, traveller{})); diff != "" {
		t.Errorf("input differs (-want +got):\n%s", diff)
	}
}

func TestReadConfirmHoldLimits(t *testing.T) {
	withKey := func(key string) *bookingv1.ConfirmHoldRequest {
		req := request(person("Elena"))
		req.IdempotencyKey = key
		return req
	}
	tests := []struct {
		name    string
		req     *bookingv1.ConfirmHoldRequest
		wantErr string // the field the message must name; "" for accepted
	}{
		{name: "name of 100 two-byte characters is accepted", req: request(person(strings.Repeat("é", 100)))},
		{name: "key of 255 characters is accepted", req: withKey(strings.Repeat("k", 255))},
		{name: "hold id that isn't a UUID is refused", wantErr: "hold_id",
			req: &bookingv1.ConfirmHoldRequest{
				HoldId: "my-hold", Travellers: []*bookingv1.Traveller{person("Elena")}, IdempotencyKey: "k"}},
		{name: "no travellers is refused", req: request(), wantErr: "travellers"},
		{name: "missing given name is refused", req: request(person("")), wantErr: "given_name"},
		{name: "given name of only spaces is refused", req: request(person("  ")), wantErr: "given_name"},
		{name: "given name of 101 characters is refused", wantErr: "given_name",
			req: request(person(strings.Repeat("a", 101)))},
		{name: "given name with a line break is refused", req: request(person("Ele\nna")), wantErr: "given_name"},
		{name: "bad name of a later traveller is refused", req: request(person("Elena"), person("")), wantErr: "given_name"},
		{name: "family name sent but empty is refused", req: request(person("Elena", "")), wantErr: "family_name"},
		{name: "family name of 101 characters is refused", wantErr: "family_name",
			req: request(person("Elena", strings.Repeat("a", 101)))},
		{name: "no key is refused", req: withKey(""), wantErr: "idempotency_key"},
		{name: "key of 256 characters is refused", req: withKey(strings.Repeat("k", 256)), wantErr: "idempotency_key"},
		{name: "key with character 0 is refused", req: withKey("k\x00"), wantErr: "idempotency_key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := readConfirmHold(tt.req)
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("got %v, want it accepted", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("got error %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}
