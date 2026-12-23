// Lookup: pricing's part of placing a hold (ADR 0020 rule 3): today's prices of what is being held.

package pricing

import (
	"context"
	"fmt"

	"github.com/przemekulik/boldly/engine/internal/db"
)

// Prices is what one cabin of each class and one place on each trek costs, in hundredths of one currency. Both maps
// go from an ID to its price.
type Prices struct {
	Cabins map[string]int64
	Treks  map[string]int64
}

// Lookup reads today's prices of these cabin classes and treks of a voyage, in one currency (CRD, EUR or USD).
//
// It gives all of them or an error: a missing price is a mistake in our own data, and must never look like a price of
// 0. (Reading a missing key from a Go map gives 0 without any warning, so the check has to be here.)
//
// q may be bound to the caller's transaction. The IDs must be valid UUIDs in lowercase.
func Lookup(
	ctx context.Context, q *db.Queries, voyageID, currency string, classIDs, trekIDs []string,
) (Prices, error) {
	fares, err := q.ListFaresIn(ctx, db.ListFaresInParams{
		VoyageID: voyageID, Currency: currency, CabinClassIds: classIDs,
	})
	if err != nil {
		return Prices{}, fmt.Errorf("list fares: %w", err)
	}
	trekPrices, err := q.ListTrekPricesIn(ctx, db.ListTrekPricesInParams{Currency: currency, TrekIds: trekIDs})
	if err != nil {
		return Prices{}, fmt.Errorf("list trek prices: %w", err)
	}

	p := Prices{Cabins: map[string]int64{}, Treks: map[string]int64{}}
	for _, f := range fares {
		p.Cabins[f.CabinClassID] = f.Amount
	}
	for _, t := range trekPrices {
		p.Treks[t.TrekID] = t.Amount
	}
	for _, id := range classIDs {
		if _, ok := p.Cabins[id]; !ok { // ok says whether the key is there
			return Prices{}, fmt.Errorf("cabin class %s has no %s fare on voyage %s", id, currency, voyageID)
		}
	}
	for _, id := range trekIDs {
		if _, ok := p.Treks[id]; !ok {
			return Prices{}, fmt.Errorf("trek %s has no %s price", id, currency)
		}
	}
	return p, nil
}
