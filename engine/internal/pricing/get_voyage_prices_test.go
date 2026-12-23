// Integration tests for GetVoyagePrices (get_voyage_prices.go), against a test database.

package pricing

import (
	"log/slog"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/przemekulik/boldly/engine/internal/db"
	"github.com/przemekulik/boldly/engine/internal/testdb"
	pricingv1 "github.com/przemekulik/boldly/gen/go/boldly/pricing/v1"
)

// prices calls GetVoyagePrices on the database behind pool.
func prices(t *testing.T, pool *pgxpool.Pool, voyageID string) (*pricingv1.GetVoyagePricesResponse, error) {
	t.Helper()
	svc := NewService(db.New(pool), slog.New(slog.DiscardHandler))
	res, err := svc.GetVoyagePrices(t.Context(),
		connect.NewRequest(&pricingv1.GetVoyagePricesRequest{VoyageId: voyageID}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// inAll is one price in the three currencies, in whole credits, euros and dollars.
func inAll(crd, eur, usd int64) []*pricingv1.Money {
	return []*pricingv1.Money{
		{Currency: pricingv1.Currency_CURRENCY_CRD, Amount: crd * 100},
		{Currency: pricingv1.Currency_CURRENCY_EUR, Amount: eur * 100},
		{Currency: pricingv1.Currency_CURRENCY_USD, Amount: usd * 100},
	}
}

func TestGetVoyagePricesGivesEveryClassAndTrekInAllCurrencies(t *testing.T) {
	got, err := prices(t, testdb.New(t, testdb.Seeded), tauCeti)
	if err != nil {
		t.Fatal(err)
	}

	// Classes in the ship's order, treks soonest first: the same orders as in the voyage and its availability.
	want := &pricingv1.GetVoyagePricesResponse{
		CabinClasses: []*pricingv1.CabinFares{
			{CabinClassId: berth, Fares: inAll(2400, 1200, 1300)},
			{CabinClassId: "00000004-0000-7000-8000-000000000002", Fares: inAll(6000, 3000, 3300)},  // Stateroom
			{CabinClassId: "00000004-0000-7000-8000-000000000003", Fares: inAll(15000, 7500, 8200)}, // Flag Suite
		},
		Treks: []*pricingv1.TrekPrices{
			{TrekId: "00000006-0000-7000-8000-000000000003", Prices: inAll(160, 80, 90)}, // Outpost observatory trek
			{TrekId: spacewalk, Prices: inAll(600, 300, 325)},
			{TrekId: "00000006-0000-7000-8000-000000000004", Prices: inAll(120, 60, 65)}, // Ostrani bazaar trek
		},
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("prices (-want +got):\n%s", diff)
	}
}

func TestGetVoyagePricesWithoutAnyPriceGivesEmptyLists(t *testing.T) {
	pool := testdb.New(t, testdb.Seeded)
	// As the owner, because the engine may not remove prices.
	if _, err := testdb.Owner(t, pool).Exec(t.Context(), "TRUNCATE fare, trek_price"); err != nil {
		t.Fatal(err)
	}

	got, err := prices(t, pool, tauCeti)
	if err != nil || len(got.GetCabinClasses()) != 0 || len(got.GetTreks()) != 0 {
		t.Errorf("got %v, %v; want empty lists and no error", got, err)
	}
}

func TestGetVoyagePricesErrors(t *testing.T) {
	tests := []struct {
		name     string
		voyageID string
		wantCode connect.Code
	}{
		{name: "unknown voyage gives not found", voyageID: "00000003-0000-7000-8000-000000000099",
			wantCode: connect.CodeNotFound},
		{name: "id that isn't a UUID gives invalid argument", voyageID: "abc", wantCode: connect.CodeInvalidArgument},
	}
	pool := testdb.New(t, testdb.Seeded)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := prices(t, pool, tt.voyageID); connect.CodeOf(err) != tt.wantCode {
				t.Errorf("got %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
		})
	}
}
