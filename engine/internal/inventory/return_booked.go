// ReturnBooked: inventory's part of cancelling a booking (ADR 0018).

package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// ErrVoyageDeparted is why ReturnBooked refuses: the ship has left, so nobody can buy what is returned any more.
var ErrVoyageDeparted = errors.New("voyage has departed")

// ReturnBooked puts booked cabins and trek places of a voyage back on sale. Unlike placing and confirming a hold, it
// also works on a cancelled voyage: nothing is sold here (ADR 0018 rule 1).
//
// It runs inside the caller's transaction: q must be bound to it (q.WithTx(tx)), and after any error the caller must
// roll back, because some of it may have been returned already. The caller also makes sure that a booking is returned
// only once, by locking it. cabins must be in class ID order and treks in trek ID order, the order every transaction
// locks the counters in (placeHold says why). Their prices are not used: nothing is paid back yet (ADR 0020).
func ReturnBooked(
	ctx context.Context, q *db.Queries, voyageID string, cabins []BookedCabins, treks []BookedTrek,
) error {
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
	for _, t := range treks {
		changed, err := q.ReturnBookedTrekPlaces(ctx, db.ReturnBookedTrekPlacesParams{N: t.Places, TrekID: t.TrekID})
		if err != nil {
			return fmt.Errorf("return trek places of voyage %s: %w", voyageID, err)
		}
		if changed != 1 {
			return fmt.Errorf("return trek places of voyage %s: no counter for trek %s", voyageID, t.TrekID)
		}
	}
	return nil
}
