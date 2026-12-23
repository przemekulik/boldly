// A saved booking: reading what it covers, and building the booking the contract describes.

package booking

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/gsd"
	"github.com/przemekulik/boldly/engine/internal/inventory"
	"github.com/przemekulik/boldly/engine/internal/pricing"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
)

// contents is what a booking covers, with the prices copied from its hold (ADR 0020 rule 3). None of it ever
// changes, so it can be read without locking the booking.
type contents struct {
	currency   string                   // of every price in the booking: CRD, EUR or USD
	cabins     []inventory.BookedCabins // in class ID order
	treks      []inventory.BookedTrek   // in trek ID order; empty if none
	travellers []traveller              // in the order the customer gave them
}

// total is what everything in the booking costs together, in hundredths.
func (c contents) total() int64 {
	var sum int64
	for _, b := range c.cabins {
		sum += int64(b.Cabins) * b.Price
	}
	for _, b := range c.treks {
		sum += int64(b.Places) * b.Price
	}
	return sum
}

// readContents reads what a booking covers. The caller has the booking row already, so it passes the currency.
func readContents(ctx context.Context, q *db.Queries, bookingID, currency string) (contents, error) {
	cabinRows, err := q.ListBookingCabins(ctx, bookingID)
	if err != nil {
		return contents{}, fmt.Errorf("list booking cabins: %w", err)
	}
	cabins := make([]inventory.BookedCabins, len(cabinRows))
	for i, r := range cabinRows {
		cabins[i] = inventory.BookedCabins{CabinClassID: r.CabinClassID, Cabins: r.Cabins, Price: r.Price}
	}

	trekRows, err := q.ListBookingTreks(ctx, bookingID)
	if err != nil {
		return contents{}, fmt.Errorf("list booking treks: %w", err)
	}
	treks := make([]inventory.BookedTrek, len(trekRows))
	for i, r := range trekRows {
		treks[i] = inventory.BookedTrek{TrekID: r.TrekID, Places: r.Places, Price: r.Price}
	}

	travellerRows, err := q.ListTravellers(ctx, bookingID)
	if err != nil {
		return contents{}, fmt.Errorf("list travellers: %w", err)
	}
	travellers := make([]traveller, len(travellerRows))
	for i, r := range travellerRows {
		travellers[i] = traveller{givenName: r.GivenName, familyName: r.FamilyName}
	}
	return contents{currency: currency, cabins: cabins, treks: treks, travellers: travellers}, nil
}

// toBooking builds the booking as the contract describes it.
func toBooking(row db.Booking, covers contents) *bookingv1.Booking {
	b := &bookingv1.Booking{
		Reference:      row.Reference,
		VoyageId:       row.VoyageID,
		ConfirmedAt:    timestamppb.New(row.ConfirmedAt),
		ConfirmedAtGsd: gsd.Format(row.ConfirmedAt),
		// "cancelled" → BOOKING_STATUS_CANCELLED; an unknown value becomes UNSPECIFIED (0).
		Status: bookingv1.BookingStatus(bookingv1.BookingStatus_value["BOOKING_STATUS_"+strings.ToUpper(row.Status)]),
		Total:  pricing.ToMoney(covers.currency, covers.total()),
	}
	if row.CancelledAt.Valid { // false when the column is NULL: not cancelled
		b.CancelledAt = timestamppb.New(row.CancelledAt.Time)
		b.CancelledAtGsd = new(gsd.Format(row.CancelledAt.Time)) // new gives a pointer: the field is optional
	}
	for _, c := range covers.cabins {
		b.Cabins = append(b.Cabins, &bookingv1.BookedCabins{
			CabinClassId: c.CabinClassID, Cabins: c.Cabins, Price: pricing.ToMoney(covers.currency, c.Price),
		})
	}
	for _, t := range covers.treks {
		b.Treks = append(b.Treks, &bookingv1.BookedTrek{
			TrekId: t.TrekID, Places: t.Places, Price: pricing.ToMoney(covers.currency, t.Price),
		})
	}
	for _, t := range covers.travellers {
		person := &bookingv1.Traveller{GivenName: t.givenName}
		if t.familyName != "" { // left out for a single name, never sent as ""
			person.FamilyName = &t.familyName
		}
		b.Travellers = append(b.Travellers, person)
	}
	return b
}
