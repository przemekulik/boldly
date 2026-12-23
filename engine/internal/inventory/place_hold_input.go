// readPlaceHold: the input checks PlaceHold makes before it touches the database, and the clean input they give.

package inventory

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// maxKeyLength is the longest idempotency key, in characters; the hold table refuses longer ones too.
const maxKeyLength = 255

// holdInput is a PlaceHold request that passed the checks, with every ID in its standard lowercase form, so a
// retry that writes an ID differently still matches the first try.
type holdInput struct {
	voyageID string
	claims   []claim // sorted by cabin class ID: the order the counters are changed in (no deadlocks)
	key      string
}

// claim is some cabins of one class.
type claim struct {
	cabinClassID string
	cabins       int32
}

// readPlaceHold checks the form of req: what can be known without the database. Its error message is a fixed
// reason without the client's values, fit for both the client and the security log.
func readPlaceHold(req *inventoryv1.PlaceHoldRequest) (holdInput, error) {
	voyageID, err := uuid.Parse(req.GetVoyageId())
	if err != nil {
		return holdInput{}, errors.New("voyage_id is not a UUID")
	}

	if len(req.GetCabins()) == 0 {
		return holdInput{}, errors.New("cabins is empty")
	}
	claims := make([]claim, 0, len(req.GetCabins()))
	for _, c := range req.GetCabins() {
		id, err := uuid.Parse(c.GetCabinClassId())
		if err != nil {
			return holdInput{}, errors.New("cabin_class_id is not a UUID")
		}
		if c.GetCabins() < 1 {
			return holdInput{}, errors.New("cabins of a class is less than 1")
		}
		claims = append(claims, claim{cabinClassID: id.String(), cabins: c.GetCabins()})
	}
	// Sorting puts a class asked for twice next to itself, so one look at each neighbour finds it.
	slices.SortFunc(claims, func(a, b claim) int { return strings.Compare(a.cabinClassID, b.cabinClassID) })
	for i := 1; i < len(claims); i++ {
		if claims[i].cabinClassID == claims[i-1].cabinClassID {
			return holdInput{}, errors.New("a cabin class is asked for twice")
		}
	}

	key := req.GetIdempotencyKey()
	if key == "" {
		return holdInput{}, errors.New("idempotency_key is missing")
	}
	// Characters, not bytes (len would count bytes): Postgres's length() in the table's check counts characters.
	if utf8.RuneCountInString(key) > maxKeyLength {
		return holdInput{}, errors.New("idempotency_key is longer than 255 characters")
	}
	// Postgres can't store the character with number 0, and no control character belongs in a key.
	if strings.ContainsFunc(key, unicode.IsControl) {
		return holdInput{}, errors.New("idempotency_key has control characters")
	}

	return holdInput{voyageID: voyageID.String(), claims: claims, key: key}, nil
}
