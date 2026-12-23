// Unit tests for money and currencies (money.go).

package pricing

import (
	"testing"

	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

func TestCurrencyCode(t *testing.T) {
	tests := []struct {
		name     string
		currency pricingv1.Currency
		want     string // "" for refused
	}{
		{name: "credits give CRD", currency: pricingv1.Currency_CURRENCY_CRD, want: "CRD"},
		{name: "euros give EUR", currency: pricingv1.Currency_CURRENCY_EUR, want: "EUR"},
		{name: "dollars give USD", currency: pricingv1.Currency_CURRENCY_USD, want: "USD"},
		{name: "left out is refused", currency: pricingv1.Currency_CURRENCY_UNSPECIFIED},
		{name: "number without a currency is refused", currency: 99},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CurrencyCode(tt.currency)
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("got %q, %t; want %q", got, ok, tt.want)
			}
			// And back: what the tables store becomes the same currency again.
			if ok && ToMoney(got, 1).GetCurrency() != tt.currency {
				t.Errorf("%q became %v, want %v", got, ToMoney(got, 1).GetCurrency(), tt.currency)
			}
		})
	}
}
