// The content of the booking module's events, as the outbox stores it (ADR 0013). No event holds the travellers: they
// are personal data (ADR 0017 rule 5).

package booking

import "github.com/przemekulik/boldly/engine/internal/inventory"

// bookingConfirmed is the content of a booking.confirmed event. It names the hold, because there is no hold.confirmed
// event.
type bookingConfirmed struct {
	Reference  string        `json:"reference"`
	CustomerID string        `json:"customerId"`
	VoyageID   string        `json:"voyageId"`
	HoldID     string        `json:"holdId"`
	Cabins     []eventCabins `json:"cabins"`
}

// bookingCancelled is the content of a booking.cancelled event. The cabins are the ones back on sale.
type bookingCancelled struct {
	Reference  string        `json:"reference"`
	CustomerID string        `json:"customerId"`
	VoyageID   string        `json:"voyageId"`
	Cabins     []eventCabins `json:"cabins"`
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
