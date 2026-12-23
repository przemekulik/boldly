// toMoney and fromCurrency: translating amounts and currencies between the engine and the REST API.

package main

import (
	"fmt"
	"strings"

	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// currencyPrefix is what protobuf's naming rules put in front of every currency: CURRENCY_EUR. The REST API says EUR.
const currencyPrefix = "CURRENCY_"

// toMoney turns an amount from the engine into the REST shape. An amount whose currency is missing or unknown to the
// REST API is an error: showing the number alone would be a wrong price.
func toMoney(m *pricingv1.Money) (api.Money, error) {
	currency := api.Currency(strings.TrimPrefix(m.GetCurrency().String(), currencyPrefix))
	if !currency.Valid() {
		return api.Money{}, fmt.Errorf("currency %s, which the REST API doesn't know", m.GetCurrency())
	}
	return api.Money{Currency: currency, Amount: m.GetAmount()}, nil
}

// fromCurrency turns a currency from a request into the engine's. The request check has already refused every word
// openapi.yaml doesn't list; one the engine doesn't know becomes UNSPECIFIED, which the engine refuses.
func fromCurrency(c api.Currency) pricingv1.Currency {
	return pricingv1.Currency(pricingv1.Currency_value[currencyPrefix+string(c)])
}
