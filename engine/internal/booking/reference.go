// The booking reference: the short ID guests read out or type, e.g. BLD-7Q4K2 (ADR 0017 rule 4).

package booking

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// referenceAlphabet is Crockford's Base32: the digits and the letters without I, L, O and U. The booking table checks
// the same format.
const referenceAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// referenceFormat matches a complete reference. MustCompile stops the program at start-up if the pattern is wrong.
var referenceFormat = regexp.MustCompile("^BLD-[" + referenceAlphabet + "]{5}$")

// checkReference checks the form of a reference a client sent. Its error message is a fixed reason without the client's
// value, fit for both the client and the security log.
func checkReference(reference string) error {
	if !referenceFormat.MatchString(reference) {
		return errors.New("reference is not a booking reference")
	}
	return nil
}

// maxReferenceDraws is how often insertBooking tries. Even with a million bookings about 1 draw in 33 is taken, so 10
// taken ones in a row mean that something is broken.
const maxReferenceDraws = 10

// newReference draws a random booking reference. It may already be taken: insertBooking takes care of that.
func newReference() string {
	b := make([]byte, 5)
	rand.Read(b) // crypto/rand, not math/rand: nobody can predict the next one. It never returns an error.
	for i := range b {
		// The remainder is a position in the alphabet. 256 byte values divide evenly by 32, so every character is
		// equally likely.
		b[i] = referenceAlphabet[int(b[i])%len(referenceAlphabet)]
	}
	return "BLD-" + string(b)
}

// insertBooking adds the booking in p under a reference from draw, and draws again while the reference is taken.
// p.Reference is filled in here. q must be bound to the transaction that confirms the hold (q.WithTx(tx)).
//
// draw is a function passed as a value: the engine passes newReference, and tests one whose answers they choose.
func insertBooking(
	ctx context.Context, q *db.Queries, p db.InsertBookingParams, draw func() string,
) (db.Booking, error) {
	for range maxReferenceDraws {
		p.Reference = draw()
		row, err := q.InsertBooking(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // the reference is taken
		}
		if err != nil {
			return db.Booking{}, fmt.Errorf("insert booking: %w", err)
		}
		return row, nil
	}
	return db.Booking{}, fmt.Errorf("insert booking: no free reference in %d draws", maxReferenceDraws)
}
