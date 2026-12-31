// toVoyage, toAvailability, toHold, toBooking and their helpers: turning the engine's answers (protobuf messages) into
// the REST API's shapes.

package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	bookingv1 "github.com/przemekulik/boldly/gen/go/boldly/booking/v1"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
	inventoryv1 "github.com/przemekulik/boldly/gen/go/boldly/inventory/v1"
)

// toDestination turns one destination from the engine into the REST shape; it fails as toVoyage does.
func toDestination(d *catalogv1.Destination) (api.Destination, error) {
	id, err := uuid.Parse(d.GetId())
	if err != nil {
		return api.Destination{}, fmt.Errorf("destination id %q: %w", d.GetId(), err)
	}
	kind := api.DestinationKind(enumWord(d.GetKind().String(), "DESTINATION_KIND_"))
	if !kind.Valid() {
		return api.Destination{}, fmt.Errorf("destination %s has kind %s, which the REST API doesn't know", id, d.GetKind())
	}
	atmosphere := api.DestinationAtmosphere(enumWord(d.GetAtmosphere().String(), "ATMOSPHERE_"))
	if !atmosphere.Valid() {
		return api.Destination{}, fmt.Errorf("destination %s has atmosphere %s, which the REST API doesn't know",
			id, d.GetAtmosphere())
	}
	return api.Destination{
		Id: id, Name: d.GetName(), Description: d.GetDescription(), Kind: kind,
		Gravity: d.GetGravity(), Atmosphere: atmosphere,
	}, nil
}

// toVoyage turns one voyage from the engine into the REST shape. It fails only if the engine sent something the
// REST API can't show (an ID that isn't a UUID, an unknown status or kind): that is our fault, not the client's.
func toVoyage(v *catalogv1.Voyage) (api.Voyage, error) {
	id, err := uuid.Parse(v.GetId())
	if err != nil {
		return api.Voyage{}, fmt.Errorf("voyage id %q: %w", v.GetId(), err)
	}
	starshipID, err := uuid.Parse(v.GetStarship().GetId())
	if err != nil {
		return api.Voyage{}, fmt.Errorf("starship id %q: %w", v.GetStarship().GetId(), err)
	}
	status := api.VoyageStatus(enumWord(v.GetStatus().String(), "VOYAGE_STATUS_"))
	if !status.Valid() {
		return api.Voyage{}, fmt.Errorf("voyage %s has status %s, which the REST API doesn't know", id, v.GetStatus())
	}

	cabinClasses := make([]api.CabinClass, len(v.GetStarship().GetCabinClasses())) // [] rather than null when empty
	for i, c := range v.GetStarship().GetCabinClasses() {
		cabinClassID, err := uuid.Parse(c.GetId())
		if err != nil {
			return api.Voyage{}, fmt.Errorf("cabin class id %q: %w", c.GetId(), err)
		}
		cabinClasses[i] = api.CabinClass{
			Id: cabinClassID, Name: c.GetName(), Description: c.GetDescription(),
			GuestsPerCabin: c.GetGuestsPerCabin(), CabinCount: c.GetCabinCount(),
		}
	}

	itinerary := make([]api.PortCall, len(v.GetItinerary()))
	for i, p := range v.GetItinerary() {
		destination, err := toDestination(p.GetDestination())
		if err != nil {
			return api.Voyage{}, err
		}
		treks := make([]api.Trek, len(p.GetTreks())) // [] rather than null when there are none
		for j, t := range p.GetTreks() {
			trekID, err := uuid.Parse(t.GetId())
			if err != nil {
				return api.Voyage{}, fmt.Errorf("trek id %q: %w", t.GetId(), err)
			}
			treks[j] = api.Trek{
				Id:          trekID,
				Name:        t.GetName(),
				Description: t.GetDescription(),
				StartsAt:    t.GetStartsAt().AsTime(),
				StartsAtGsd: t.GetStartsAtGsd(),
				EndsAt:      t.GetEndsAt().AsTime(),
				EndsAtGsd:   t.GetEndsAtGsd(),
			}
		}
		itinerary[i] = api.PortCall{
			Destination:  destination,
			ArrivesAt:    p.GetArrivesAt().AsTime(),
			ArrivesAtGsd: p.GetArrivesAtGsd(),
			DepartsAt:    p.GetDepartsAt().AsTime(),
			DepartsAtGsd: p.GetDepartsAtGsd(),
			Treks:        treks,
		}
	}

	departsFrom, err := toDestination(v.GetDepartsFrom())
	if err != nil {
		return api.Voyage{}, fmt.Errorf("where voyage %s departs from: %w", id, err)
	}
	returnsTo, err := toDestination(v.GetReturnsTo())
	if err != nil {
		return api.Voyage{}, fmt.Errorf("where voyage %s returns to: %w", id, err)
	}

	return api.Voyage{
		Id:          id,
		Name:        v.GetName(),
		Description: v.GetDescription(),
		Starship: api.Starship{
			Id: starshipID, Name: v.GetStarship().GetName(), Description: v.GetStarship().GetDescription(), Registry: v.GetStarship().GetRegistry(),
			CabinClasses: cabinClasses,
		},
		DepartsAt:    v.GetDepartsAt().AsTime(),
		DepartsAtGsd: v.GetDepartsAtGsd(),
		DepartsFrom:  departsFrom,
		ReturnsAt:    v.GetReturnsAt().AsTime(),
		ReturnsAtGsd: v.GetReturnsAtGsd(),
		ReturnsTo:    returnsTo,
		Status:       status,
		Itinerary:    itinerary,
	}, nil
}

// toAvailability turns the engine's cabins and trek places left into the REST shape. Like toVoyage, it fails only on
// an ID that isn't a UUID: our fault.
func toAvailability(a *inventoryv1.GetVoyageAvailabilityResponse) (api.VoyageAvailability, error) {
	out := api.VoyageAvailability{
		CabinClasses: make([]api.CabinAvailability, len(a.GetCabinClasses())),
		Treks:        make([]api.TrekAvailability, len(a.GetTreks())),
	}
	for i, c := range a.GetCabinClasses() {
		id, err := uuid.Parse(c.GetCabinClassId())
		if err != nil {
			return api.VoyageAvailability{}, fmt.Errorf("cabin class id %q: %w", c.GetCabinClassId(), err)
		}
		out.CabinClasses[i] = api.CabinAvailability{CabinClassId: id, CabinsLeft: c.GetCabinsLeft()}
	}
	for i, t := range a.GetTreks() {
		id, err := uuid.Parse(t.GetTrekId())
		if err != nil {
			return api.VoyageAvailability{}, fmt.Errorf("trek id %q: %w", t.GetTrekId(), err)
		}
		out.Treks[i] = api.TrekAvailability{TrekId: id, PlacesLeft: t.GetPlacesLeft()}
	}
	return out, nil
}

// --- Helpers ---

// enumWord turns a protobuf enum value's name into the plain word the REST API uses, e.g.
// "VOYAGE_STATUS_DELAYED" with prefix "VOYAGE_STATUS_" gives "delayed". The long names are a protobuf naming rule
// that REST clients shouldn't have to see.
func enumWord(name, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(name, prefix))
}

// toHold turns a hold from the engine into the REST shape. Like toVoyage, it fails only if the engine sent something
// the REST API can't show (an ID that isn't a UUID, an unknown status or currency): our fault, not the client's.
func toHold(h *inventoryv1.Hold) (api.Hold, error) {
	id, err := uuid.Parse(h.GetId())
	if err != nil {
		return api.Hold{}, fmt.Errorf("hold id %q: %w", h.GetId(), err)
	}
	voyageID, err := uuid.Parse(h.GetVoyageId())
	if err != nil {
		return api.Hold{}, fmt.Errorf("voyage id %q: %w", h.GetVoyageId(), err)
	}
	status := api.HoldStatus(enumWord(h.GetStatus().String(), "HOLD_STATUS_"))
	if !status.Valid() {
		return api.Hold{}, fmt.Errorf("hold %s has status %s, which the REST API doesn't know", id, h.GetStatus())
	}
	cabins := make([]api.HeldCabins, len(h.GetCabins()))
	for i, c := range h.GetCabins() {
		classID, err := uuid.Parse(c.GetCabinClassId())
		if err != nil {
			return api.Hold{}, fmt.Errorf("cabin class id %q: %w", c.GetCabinClassId(), err)
		}
		price, err := toMoney(c.GetPrice())
		if err != nil {
			return api.Hold{}, fmt.Errorf("price of cabin class %s: %w", classID, err)
		}
		cabins[i] = api.HeldCabins{CabinClassId: classID, Cabins: c.GetCabins(), Price: price}
	}
	treks := make([]api.HeldTrek, len(h.GetTreks())) // never nil, so none gives [] in the JSON, not null
	for i, t := range h.GetTreks() {
		trekID, err := uuid.Parse(t.GetTrekId())
		if err != nil {
			return api.Hold{}, fmt.Errorf("trek id %q: %w", t.GetTrekId(), err)
		}
		price, err := toMoney(t.GetPrice())
		if err != nil {
			return api.Hold{}, fmt.Errorf("price of trek %s: %w", trekID, err)
		}
		treks[i] = api.HeldTrek{TrekId: trekID, Places: t.GetPlaces(), Price: price}
	}
	total, err := toMoney(h.GetTotal())
	if err != nil {
		return api.Hold{}, fmt.Errorf("total of hold %s: %w", id, err)
	}
	return api.Hold{
		Id:           id,
		Status:       status,
		VoyageId:     voyageID,
		Cabins:       cabins,
		Treks:        treks,
		Total:        total,
		ExpiresAt:    h.GetExpiresAt().AsTime(),
		ExpiresAtGsd: h.GetExpiresAtGsd(),
	}, nil
}

// toBooking turns a booking from the engine into the REST shape. Like toVoyage, it fails only if the engine sent
// something the REST API can't show (an ID that isn't a UUID, an unknown status or currency): our fault, not the
// client's.
func toBooking(b *bookingv1.Booking) (api.Booking, error) {
	voyageID, err := uuid.Parse(b.GetVoyageId())
	if err != nil {
		return api.Booking{}, fmt.Errorf("voyage id %q: %w", b.GetVoyageId(), err)
	}
	status := api.BookingStatus(enumWord(b.GetStatus().String(), "BOOKING_STATUS_"))
	if !status.Valid() {
		return api.Booking{}, fmt.Errorf("booking %s has status %s, which the REST API doesn't know",
			b.GetReference(), b.GetStatus())
	}
	var cancelledAt *time.Time // nil, so left out of the JSON, unless the booking is cancelled
	if b.GetCancelledAt() != nil {
		cancelledAt = new(b.GetCancelledAt().AsTime())
	}
	cabins := make([]api.BookedCabins, len(b.GetCabins()))
	for i, c := range b.GetCabins() {
		classID, err := uuid.Parse(c.GetCabinClassId())
		if err != nil {
			return api.Booking{}, fmt.Errorf("cabin class id %q: %w", c.GetCabinClassId(), err)
		}
		price, err := toMoney(c.GetPrice())
		if err != nil {
			return api.Booking{}, fmt.Errorf("price of cabin class %s: %w", classID, err)
		}
		cabins[i] = api.BookedCabins{CabinClassId: classID, Cabins: c.GetCabins(), Price: price}
	}
	treks := make([]api.BookedTrek, len(b.GetTreks())) // never nil, so none gives [] in the JSON, not null
	for i, t := range b.GetTreks() {
		trekID, err := uuid.Parse(t.GetTrekId())
		if err != nil {
			return api.Booking{}, fmt.Errorf("trek id %q: %w", t.GetTrekId(), err)
		}
		price, err := toMoney(t.GetPrice())
		if err != nil {
			return api.Booking{}, fmt.Errorf("price of trek %s: %w", trekID, err)
		}
		treks[i] = api.BookedTrek{TrekId: trekID, Places: t.GetPlaces(), Price: price}
	}
	total, err := toMoney(b.GetTotal())
	if err != nil {
		return api.Booking{}, fmt.Errorf("total of booking %s: %w", b.GetReference(), err)
	}
	travellers := make([]api.Traveller, len(b.GetTravellers()))
	for i, t := range b.GetTravellers() {
		// The field itself, not GetFamilyName, which would turn "left out" (nil) into "".
		travellers[i] = api.Traveller{GivenName: t.GetGivenName(), FamilyName: t.FamilyName}
	}
	return api.Booking{
		Reference:      b.GetReference(),
		Status:         status,
		VoyageId:       voyageID,
		Cabins:         cabins,
		Treks:          treks,
		Total:          total,
		Travellers:     travellers,
		ConfirmedAt:    b.GetConfirmedAt().AsTime(),
		ConfirmedAtGsd: b.GetConfirmedAtGsd(),
		CancelledAt:    cancelledAt,
		CancelledAtGsd: b.CancelledAtGsd, // a pointer on both sides: nil, left out, stays nil
	}, nil
}
