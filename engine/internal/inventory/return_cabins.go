// ReturnCabins: inventory's part of cancelling a booking (ADR 0018).

package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// ErrVoyageDeparted is why ReturnCabins refuses: the ship has left, so nobody can buy the cabins any more.
var ErrVoyageDeparted = errors.New("voyage has departed")

// ReturnCabins puts booked cabins of a voyage back on sale. Unlike placing and confirming a hold, it also works on a
// cancelled voyage: nothing is sold here (ADR 0018 rule 1).
//
// It runs inside the caller's transaction: q must be bound to it (q.WithTx(tx)), and after any error the caller must
// roll back, because some cabins may have been returned already. The caller also makes sure that a booking's cabins
// are returned only once, by locking the booking. cabins must be in class ID order, the order every transaction locks
// the counters in (placeHold says why).
func ReturnCabins(ctx context.Context, q *db.Queries, voyageID string, cabins []BookedCabins) error {
	voyage, err := q.GetVoyageForHold(ctx, voyageID)
	if err != nil {
		return fmt.Errorf("get voyage %s: %w", voyageID, err)
	}
	if voyageDeparted(voyage) {
		return ErrVoyageDeparted
	}

	for _, c := range cabins {
		changed, err := q.ReturnBookedCabins(ctx, db.ReturnBookedCabinsParams{
			N: c.Cabins, VoyageID: voyageID, CabinClassID: c.CabinClassID,
		})
		if err != nil {
			return fmt.Errorf("return cabins of voyage %s: %w", voyageID, err)
		}
		if changed != 1 {
			return fmt.Errorf("return cabins of voyage %s: no counter for cabin class %s", voyageID, c.CabinClassID)
		}
	}
	return nil
}
