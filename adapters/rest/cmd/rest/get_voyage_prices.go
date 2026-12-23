// GetVoyagePrices: GET /v1/voyages/{id}/prices, which asks the engine what a voyage's cabins and treks cost.

package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// GetVoyagePrices answers GET /v1/voyages/{id}/prices: it asks the engine for the prices and translates the answer.
func (s server) GetVoyagePrices(
	ctx context.Context, req api.GetVoyagePricesRequestObject,
) (api.GetVoyagePricesResponseObject, error) {
	resp, err := s.engine.GetVoyagePrices(ctx,
		connect.NewRequest(&pricingv1.GetVoyagePricesRequest{VoyageId: req.Id.String()}))
	if err != nil {
		// The same answers as GetVoyage: 404 for an unknown voyage, 400 for bad input, anything else is ours.
		problem, ok := clientProblem(err)
		switch {
		case ok && problem.Status == http.StatusNotFound:
			return api.GetVoyagePrices404ApplicationProblemPlusJSONResponse{
				NotFoundApplicationProblemPlusJSONResponse: api.NotFoundApplicationProblemPlusJSONResponse(problem),
			}, nil
		case ok && problem.Status == http.StatusBadRequest:
			return api.GetVoyagePrices400ApplicationProblemPlusJSONResponse{
				BadRequestApplicationProblemPlusJSONResponse: api.BadRequestApplicationProblemPlusJSONResponse(problem),
			}, nil
		default:
			return nil, fmt.Errorf("get prices of voyage %s from the engine: %w", req.Id, err)
		}
	}

	prices, err := toVoyagePrices(resp.Msg)
	if err != nil {
		return nil, err // our fault, as in GetVoyage
	}
	return api.GetVoyagePrices200JSONResponse(prices), nil
}

// toVoyagePrices turns a voyage's prices from the engine into the REST shape. Like toVoyage, it fails only if the
// engine sent something the REST API can't show (an ID that isn't a UUID, an unknown currency).
func toVoyagePrices(p *pricingv1.GetVoyagePricesResponse) (api.VoyagePrices, error) {
	out := api.VoyagePrices{
		CabinClasses: make([]api.CabinFares, len(p.GetCabinClasses())),
		Treks:        make([]api.TrekPrices, len(p.GetTreks())),
	}
	for i, c := range p.GetCabinClasses() {
		id, err := uuid.Parse(c.GetCabinClassId())
		if err != nil {
			return api.VoyagePrices{}, fmt.Errorf("cabin class id %q: %w", c.GetCabinClassId(), err)
		}
		fares, err := toMoneyList(c.GetFares())
		if err != nil {
			return api.VoyagePrices{}, fmt.Errorf("fares of cabin class %s: %w", id, err)
		}
		out.CabinClasses[i] = api.CabinFares{CabinClassId: id, Fares: fares}
	}
	for i, t := range p.GetTreks() {
		id, err := uuid.Parse(t.GetTrekId())
		if err != nil {
			return api.VoyagePrices{}, fmt.Errorf("trek id %q: %w", t.GetTrekId(), err)
		}
		prices, err := toMoneyList(t.GetPrices())
		if err != nil {
			return api.VoyagePrices{}, fmt.Errorf("prices of trek %s: %w", id, err)
		}
		out.Treks[i] = api.TrekPrices{TrekId: id, Prices: prices}
	}
	return out, nil
}

// toMoneyList turns amounts from the engine into the REST shape. An amount whose currency the REST API doesn't know
// is an error: showing the number alone would be a wrong price.
func toMoneyList(list []*pricingv1.Money) ([]api.Money, error) {
	out := make([]api.Money, len(list))
	for i, m := range list {
		// CURRENCY_EUR → "EUR". Not enumWord, which makes lowercase words.
		currency := api.Currency(strings.TrimPrefix(m.GetCurrency().String(), "CURRENCY_"))
		if !currency.Valid() {
			return nil, fmt.Errorf("currency %s, which the REST API doesn't know", m.GetCurrency())
		}
		out[i] = api.Money{Currency: currency, Amount: m.GetAmount()}
	}
	return out, nil
}
