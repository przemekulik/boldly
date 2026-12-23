// A saved hold: reading what it claims, working out its status, and building the hold the contract describes.

package inventory

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	"github.com/przemekulik/boldly/engine/internal/pricing"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// contents is what a hold claims, with the prices fixed when it was placed (ADR 0020 rule 3).
type contents struct {
	currency string       // of every price in the hold: CRD, EUR or USD
	cabins   []heldCabins // in class ID order
	treks    []heldTrek   // in trek ID order; empty if none
}

// heldCabins is a claim on cabins with the price of one cabin, in hundredths. claim is embedded (a field with a type
// but no name), so its fields can be used as if they were heldCabins' own: h.cabins.
type heldCabins struct {
	claim
	price int64
}

// heldTrek is a claim on trek places with the price of one place, in hundredths.
type heldTrek struct {
	trekClaim
	price int64
}

// total is what everything in the hold costs together, in hundredths.
func (c contents) total() int64 {
	var sum int64
	for _, h := range c.cabins {
		sum += int64(h.cabins) * h.price
	}
	for _, h := range c.treks {
		sum += int64(h.places) * h.price
	}
	return sum
}

// readContents reads what a saved hold claims. The caller has the hold row already, so it passes the currency.
func readContents(ctx context.Context, q *db.Queries, holdID, currency string) (contents, error) {
	cabinRows, err := q.ListHoldCabins(ctx, holdID)
	if err != nil {
		return contents{}, fmt.Errorf("list hold cabins: %w", err)
	}
	trekRows, err := q.ListHoldTreks(ctx, holdID)
	if err != nil {
		return contents{}, fmt.Errorf("list hold treks: %w", err)
	}
	c := contents{
		currency: currency, cabins: make([]heldCabins, len(cabinRows)), treks: make([]heldTrek, len(trekRows)),
	}
	for i, r := range cabinRows {
		c.cabins[i] = heldCabins{claim: claim{cabinClassID: r.CabinClassID, cabins: r.Cabins}, price: r.Price}
	}
	for i, r := range trekRows {
		c.treks[i] = heldTrek{trekClaim: trekClaim{trekID: r.TrekID, places: r.Places}, price: r.Price}
	}
	return c, nil
}

// visibleStatus is the status a customer sees, from the hold table's status and whether the hold's time is up. The table
// alone isn't enough: a hold stays "active" there until the hold-expiry loop releases it, up to 30 seconds late, but
// it can't be confirmed any more.
func visibleStatus(status string, expired bool) inventoryv1.HoldStatus {
	switch {
	case status == "confirmed": // first: its time passes too, but it is a booking by then
		return inventoryv1.HoldStatus_HOLD_STATUS_CONFIRMED
	case status == "released", status == "active" && expired:
		return inventoryv1.HoldStatus_HOLD_STATUS_EXPIRED
	case status == "active":
		return inventoryv1.HoldStatus_HOLD_STATUS_ACTIVE
	default: // a status added to the table but not here
		return inventoryv1.HoldStatus_HOLD_STATUS_UNSPECIFIED
	}
}

// toHold builds the hold as the contract describes it.
func toHold(
	id, voyageID string, holds contents, expiresAt time.Time, status inventoryv1.HoldStatus,
) *inventoryv1.Hold {
	h := &inventoryv1.Hold{
		Id:           id,
		VoyageId:     voyageID,
		ExpiresAt:    timestamppb.New(expiresAt),
		ExpiresAtGsd: gsd.Format(expiresAt),
		Status:       status,
		Total:        pricing.ToMoney(holds.currency, holds.total()),
	}
	for _, c := range holds.cabins {
		h.Cabins = append(h.Cabins, &inventoryv1.HeldCabins{
			CabinClassId: c.cabinClassID, Cabins: c.cabins, Price: pricing.ToMoney(holds.currency, c.price),
		})
	}
	for _, t := range holds.treks {
		h.Treks = append(h.Treks, &inventoryv1.HeldTrek{
			TrekId: t.trekID, Places: t.places, Price: pricing.ToMoney(holds.currency, t.price),
		})
	}
	return h
}
