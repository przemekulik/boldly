// readConfirmHold: the input checks ConfirmHold makes before it touches the database, and the clean input they give.

package booking

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// The longest texts accepted, in characters. The booking table refuses longer keys too.
const (
	maxKeyLength  = 255
	maxNameLength = 100
)

// confirmInput is a ConfirmHold request that passed the checks: the hold ID in its standard lowercase form and the
// names without surrounding spaces, so a retry that writes them differently still matches the first try.
type confirmInput struct {
	holdID     string
	travellers []traveller // in the order the customer gave them
	key        string
}

// traveller is one person on board.
type traveller struct {
	givenName  string
	familyName string // "" for someone with a single name
}

// readConfirmHold checks the form of req: what can be known without the database. Whether everyone fits in the cabins
// can't. Its error message is a fixed reason without the client's values, fit for both the client and the security
// log; names are personal data (ADR 0007).
func readConfirmHold(req *bookingv1.ConfirmHoldRequest) (confirmInput, error) {
	holdID, err := uuid.Parse(req.GetHoldId())
	if err != nil {
		return confirmInput{}, errors.New("hold_id is not a UUID")
	}

	if len(req.GetTravellers()) == 0 {
		return confirmInput{}, errors.New("travellers is empty")
	}
	travellers := make([]traveller, len(req.GetTravellers()))
	for i, t := range req.GetTravellers() {
		given := strings.TrimSpace(t.GetGivenName())
		if !validText(given, maxNameLength) {
			return confirmInput{}, errors.New("a given_name is missing, longer than 100 characters or has control characters")
		}
		family := strings.TrimSpace(t.GetFamilyName())
		// An optional field is a pointer in Go: nil means it was left out, which is fine. Sent but empty is not.
		if t.FamilyName != nil && !validText(family, maxNameLength) {
			return confirmInput{}, errors.New("a family_name is empty, longer than 100 characters or has control characters")
		}
		travellers[i] = traveller{givenName: given, familyName: family}
	}

	if !validText(req.GetIdempotencyKey(), maxKeyLength) {
		return confirmInput{}, errors.New("idempotency_key is missing, longer than 255 characters or has control characters")
	}

	return confirmInput{holdID: holdID.String(), travellers: travellers, key: req.GetIdempotencyKey()}, nil
}

// validText says whether s has 1 to limit characters (not bytes, which len would count), none of them a control
// character: a line break has no place in a name, and Postgres can't store the character with number 0 at all.
func validText(s string, limit int) bool {
	return s != "" && utf8.RuneCountInString(s) <= limit && !strings.ContainsFunc(s, unicode.IsControl)
}
