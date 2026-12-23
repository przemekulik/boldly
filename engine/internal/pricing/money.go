// Money and currencies: translating between the contract and the database, for every module that handles prices.

package pricing

import (
	"strings"

	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// currencyPrefix is what protobuf's naming rules put in front of every currency: CURRENCY_EUR.
const currencyPrefix = "CURRENCY_"

// ToMoney builds an amount as the contract describes it, from a table's columns: a currency such as "EUR" and an amount
// in hundredths. A currency the contract doesn't know becomes UNSPECIFIED (0).
func ToMoney(currency string, amount int64) *pricingv1.Money {
	return &pricingv1.Money{
		Currency: pricingv1.Currency(pricingv1.Currency_value[currencyPrefix+currency]),
		Amount:   amount,
	}
}

// CurrencyCode gives a currency from a request as the tables store it: CURRENCY_EUR → "EUR". ok is false if the client
// left it out or sent one that doesn't exist.
func CurrencyCode(c pricingv1.Currency) (code string, ok bool) {
	name, known := pricingv1.Currency_name[int32(c)]
	if !known || c == pricingv1.Currency_CURRENCY_UNSPECIFIED {
		return "", false
	}
	return strings.TrimPrefix(name, currencyPrefix), true
}
