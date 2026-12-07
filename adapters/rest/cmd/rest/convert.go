// toVoyage and its helpers: turning the engine's answers (protobuf messages) into the REST API's shapes.

package main

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// toVoyage turns one voyage from the engine into the REST shape. It fails only if the engine sent something the
// REST API can't show (an id that isn't a UUID, an unknown status or kind): that is our fault, not the client's.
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

	itinerary := make([]api.PortCall, len(v.GetItinerary()))
	for i, p := range v.GetItinerary() {
		destinationID, err := uuid.Parse(p.GetDestination().GetId())
		if err != nil {
			return api.Voyage{}, fmt.Errorf("destination id %q: %w", p.GetDestination().GetId(), err)
		}
		kind := api.DestinationKind(enumWord(p.GetDestination().GetKind().String(), "DESTINATION_KIND_"))
		if !kind.Valid() {
			return api.Voyage{}, fmt.Errorf("destination %s has kind %s, which the REST API doesn't know",
				destinationID, p.GetDestination().GetKind())
		}
		itinerary[i] = api.PortCall{
			Destination:  api.Destination{Id: destinationID, Name: p.GetDestination().GetName(), Kind: kind},
			ArrivesAt:    p.GetArrivesAt().AsTime(),
			ArrivesAtGsd: p.GetArrivesAtGsd(),
			DepartsAt:    p.GetDepartsAt().AsTime(),
			DepartsAtGsd: p.GetDepartsAtGsd(),
		}
	}

	return api.Voyage{
		Id:           id,
		Name:         v.GetName(),
		Starship:     api.Starship{Id: starshipID, Name: v.GetStarship().GetName(), Registry: v.GetStarship().GetRegistry()},
		DepartsAt:    v.GetDepartsAt().AsTime(),
		DepartsAtGsd: v.GetDepartsAtGsd(),
		ReturnsAt:    v.GetReturnsAt().AsTime(),
		ReturnsAtGsd: v.GetReturnsAtGsd(),
		Status:       status,
		Itinerary:    itinerary,
	}, nil
}

// --- Helpers ---

// enumWord turns a protobuf enum value's name into the plain word the REST API uses, e.g.
// "VOYAGE_STATUS_DELAYED" with prefix "VOYAGE_STATUS_" gives "delayed". The long names are a protobuf naming rule
// that REST clients shouldn't have to see (decided in step 6a).
func enumWord(name, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(name, prefix))
}
