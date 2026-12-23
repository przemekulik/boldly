// A saved booking: reading its cabins and travellers, and building the booking the contract describes.

package booking

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	"github.com/przemekulik/boldly/engine/internal/inventory"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// readContents reads what a booking covers: its cabins, in class ID order, and its travellers, in the order the
// customer gave them. Neither ever changes, so it doesn't matter whether the booking is locked.
func readContents(ctx context.Context, q *db.Queries, bookingID string) ([]inventory.BookedCabins, []traveller, error) {
	cabinRows, err := q.ListBookingCabins(ctx, bookingID)
	if err != nil {
		return nil, nil, fmt.Errorf("list booking cabins: %w", err)
	}
	cabins := make([]inventory.BookedCabins, len(cabinRows))
	for i, r := range cabinRows {
		cabins[i] = inventory.BookedCabins{CabinClassID: r.CabinClassID, Cabins: r.Cabins}
	}

	travellerRows, err := q.ListTravellers(ctx, bookingID)
	if err != nil {
		return nil, nil, fmt.Errorf("list travellers: %w", err)
	}
	travellers := make([]traveller, len(travellerRows))
	for i, r := range travellerRows {
		travellers[i] = traveller{givenName: r.GivenName, familyName: r.FamilyName}
	}
	return cabins, travellers, nil
}

// toBooking builds the booking as the contract describes it.
func toBooking(row db.Booking, cabins []inventory.BookedCabins, travellers []traveller) *bookingv1.Booking {
	b := &bookingv1.Booking{
		Reference:      row.Reference,
		VoyageId:       row.VoyageID,
		ConfirmedAt:    timestamppb.New(row.ConfirmedAt),
		ConfirmedAtGsd: gsd.Format(row.ConfirmedAt),
		// "cancelled" → BOOKING_STATUS_CANCELLED; an unknown value becomes UNSPECIFIED (0).
		Status: bookingv1.BookingStatus(bookingv1.BookingStatus_value["BOOKING_STATUS_"+strings.ToUpper(row.Status)]),
	}
	if row.CancelledAt.Valid { // false when the column is NULL: not cancelled
		b.CancelledAt = timestamppb.New(row.CancelledAt.Time)
		b.CancelledAtGsd = new(gsd.Format(row.CancelledAt.Time)) // new gives a pointer: the field is optional
	}
	for _, c := range cabins {
		b.Cabins = append(b.Cabins, &bookingv1.BookedCabins{CabinClassId: c.CabinClassID, Cabins: c.Cabins})
	}
	for _, t := range travellers {
		person := &bookingv1.Traveller{GivenName: t.givenName}
		if t.familyName != "" { // left out for a single name, never sent as ""
			person.FamilyName = &t.familyName
		}
		b.Travellers = append(b.Travellers, person)
	}
	return b
}
