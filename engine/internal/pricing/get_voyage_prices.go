// GetVoyagePrices: what each cabin class and each trek of one voyage costs, in every currency (ADR 0020).

package pricing

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// GetVoyagePrices returns the fares per cabin class of one voyage, in the ship's order, and the prices per trek,
// soonest first.
func (s *Service) GetVoyagePrices(
	ctx context.Context,
	req *connect.Request[pricingv1.GetVoyagePricesRequest],
) (*connect.Response[pricingv1.GetVoyagePricesResponse], error) {
	parsed, err := uuid.Parse(req.Msg.GetVoyageId())
	if err != nil {
		err := errors.New("voyage_id is not a UUID") // a fixed reason, without the client's value
		return nil, s.errs.Reject(ctx, err.Error(), err)
	}
	id := parsed.String()

	fareRows, err := s.q.ListVoyageFares(ctx, id)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("list voyage fares: %w", err))
	}
	// No rows: either the voyage doesn't exist, or nothing on it has a fare. Only the first is an error.
	if len(fareRows) == 0 {
		exists, err := s.q.VoyageExists(ctx, id)
		if err != nil {
			return nil, s.errs.Hide(ctx, fmt.Errorf("voyage exists: %w", err))
		}
		if !exists {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("voyage %q not found", id))
		}
	}
	trekRows, err := s.q.ListVoyageTrekPrices(ctx, id)
	if err != nil {
		return nil, s.errs.Hide(ctx, fmt.Errorf("list voyage trek prices: %w", err))
	}

	// The database gives one row per price; the answer has one entry per cabin class or trek, with its prices inside.
	// The rows of one class follow each other (the queries' ORDER BY), so a new ID starts a new entry.
	res := &pricingv1.GetVoyagePricesResponse{}
	for _, r := range fareRows {
		last := len(res.CabinClasses) - 1
		if last < 0 || res.CabinClasses[last].GetCabinClassId() != r.CabinClassID {
			res.CabinClasses = append(res.CabinClasses, &pricingv1.CabinFares{CabinClassId: r.CabinClassID})
			last++
		}
		entry := res.CabinClasses[last]
		entry.Fares = append(entry.Fares, toMoney(r.Currency, r.Amount))
	}
	for _, r := range trekRows {
		last := len(res.Treks) - 1
		if last < 0 || res.Treks[last].GetTrekId() != r.TrekID {
			res.Treks = append(res.Treks, &pricingv1.TrekPrices{TrekId: r.TrekID})
			last++
		}
		entry := res.Treks[last]
		entry.Prices = append(entry.Prices, toMoney(r.Currency, r.Amount))
	}
	return connect.NewResponse(res), nil
}

// toMoney builds an amount as the contract describes it, from a price table's columns.
func toMoney(currency string, amount int64) *pricingv1.Money {
	return &pricingv1.Money{
		// "EUR" → CURRENCY_EUR; a currency the contract doesn't know becomes UNSPECIFIED (0).
		Currency: pricingv1.Currency(pricingv1.Currency_value["CURRENCY_"+currency]),
		Amount:   amount,
	}
}
