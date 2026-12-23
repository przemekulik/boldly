// A saved hold: reading its cabins and treks, working out its status, and building the hold the contract describes.

package inventory

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// readClaims reads the cabins a hold claims, in class ID order.
func readClaims(ctx context.Context, q *db.Queries, holdID string) ([]claim, error) {
	rows, err := q.ListHoldCabins(ctx, holdID)
	if err != nil {
		return nil, fmt.Errorf("list hold cabins: %w", err)
	}
	claims := make([]claim, len(rows))
	for i, r := range rows {
		claims[i] = claim{cabinClassID: r.CabinClassID, cabins: r.Cabins}
	}
	return claims, nil
}

// readTreks reads the trek places a hold claims, in trek ID order.
func readTreks(ctx context.Context, q *db.Queries, holdID string) ([]trekClaim, error) {
	rows, err := q.ListHoldTreks(ctx, holdID)
	if err != nil {
		return nil, fmt.Errorf("list hold treks: %w", err)
	}
	treks := make([]trekClaim, len(rows))
	for i, r := range rows {
		treks[i] = trekClaim{trekID: r.TrekID, places: r.Places}
	}
	return treks, nil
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
	id, voyageID string, claims []claim, treks []trekClaim, expiresAt time.Time, status inventoryv1.HoldStatus,
) *inventoryv1.Hold {
	cabins := make([]*inventoryv1.CabinClaim, len(claims))
	for i, cl := range claims {
		cabins[i] = &inventoryv1.CabinClaim{CabinClassId: cl.cabinClassID, Cabins: cl.cabins}
	}
	trekClaims := make([]*inventoryv1.TrekClaim, len(treks))
	for i, t := range treks {
		trekClaims[i] = &inventoryv1.TrekClaim{TrekId: t.trekID, Places: t.places}
	}
	return &inventoryv1.Hold{
		Id:           id,
		VoyageId:     voyageID,
		Cabins:       cabins,
		Treks:        trekClaims,
		ExpiresAt:    timestamppb.New(expiresAt),
		ExpiresAtGsd: gsd.Format(expiresAt),
		Status:       status,
	}
}
