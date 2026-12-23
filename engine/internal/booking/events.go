// The content of the booking module's events, as the outbox stores it (ADR 0013). No event holds the travellers: they
// are personal data (ADR 0017 rule 5).

package booking

import "github.com/przemekulik/boldly/engine/internal/inventory"

// bookingConfirmed is the content of a booking.confirmed event. It names the hold, because there is no hold.confirmed
// event.
type bookingConfirmed struct {
	Reference  string            `json:"reference"`
	CustomerID string            `json:"customerId"`
	VoyageID   string            `json:"voyageId"`
	HoldID     string            `json:"holdId"`
	Currency   string            `json:"currency"` // of the prices below
	Cabins     []confirmedCabins `json:"cabins"`
	Treks      []confirmedTrek   `json:"treks"` // [] if none
}

// confirmedCabins is one cabin class in booking.confirmed, with the price of one cabin in hundredths. eventCabins is
// embedded (a field with a type but no name), so in the JSON its fields stand next to price.
type confirmedCabins struct {
	eventCabins
	Price int64 `json:"price"`
}

// confirmedTrek is the places on one trek in booking.confirmed, with the price of one place in hundredths.
type confirmedTrek struct {
	eventTrek
	Price int64 `json:"price"`
}

func newBookingConfirmed(reference, customerID, holdID string, hold inventory.ConfirmedHold) bookingConfirmed {
	cabins := make([]confirmedCabins, len(hold.Cabins))
	for i, c := range hold.Cabins {
		cabins[i] = confirmedCabins{eventCabins{CabinClassID: c.CabinClassID, Cabins: c.Cabins}, c.Price}
	}
	treks := make([]confirmedTrek, len(hold.Treks))
	for i, t := range hold.Treks {
		treks[i] = confirmedTrek{eventTrek{TrekID: t.TrekID, Places: t.Places}, t.Price}
	}
	return bookingConfirmed{
		Reference: reference, CustomerID: customerID, VoyageID: hold.VoyageID, HoldID: holdID,
		Currency: hold.Currency, Cabins: cabins, Treks: treks,
	}
}

// bookingCancelled is the content of a booking.cancelled event. The cabins and trek places are the ones back on
// sale; it has no prices, because nothing is paid back (ADR 0020).
type bookingCancelled struct {
	Reference  string        `json:"reference"`
	CustomerID string        `json:"customerId"`
	VoyageID   string        `json:"voyageId"`
	Cabins     []eventCabins `json:"cabins"`
	Treks      []eventTrek   `json:"treks"` // [] if none
}

// eventCabins is a number of cabins of one class.
type eventCabins struct {
	CabinClassID string `json:"cabinClassId"`
	Cabins       int32  `json:"cabins"`
}

func toEventCabins(cabins []inventory.BookedCabins) []eventCabins {
	out := make([]eventCabins, len(cabins))
	for i, c := range cabins {
		out[i] = eventCabins{CabinClassID: c.CabinClassID, Cabins: c.Cabins}
	}
	return out
}

// eventTrek is a number of places on one trek.
type eventTrek struct {
	TrekID string `json:"trekId"`
	Places int32  `json:"places"`
}

func toEventTreks(treks []inventory.BookedTrek) []eventTrek {
	out := make([]eventTrek, len(treks))
	for i, t := range treks {
		out[i] = eventTrek{TrekID: t.TrekID, Places: t.Places}
	}
	return out
}
