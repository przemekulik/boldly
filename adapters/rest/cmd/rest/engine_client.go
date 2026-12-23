// engineClient: the engine as the adapter sees it, one client per engine service the REST API uses.

package main

import (
	"github.com/przemekulik/boldly/gen/go/boldly/booking/v1/bookingv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/inventory/v1/inventoryv1connect"
	"github.com/przemekulik/boldly/gen/go/boldly/pricing/v1/pricingv1connect"
)

// engineClient has every method of the engine services the REST API uses. An interface lists methods; listing
// other interfaces inside it (embedding) means "all of their methods too". Tests pass a fake that has them all.
type engineClient interface {
	bookingv1connect.BookingServiceClient
	catalogv1connect.CatalogServiceClient
	inventoryv1connect.InventoryServiceClient
	pricingv1connect.PricingServiceClient
}

// engineClients is the real engineClient: one generated client per service. Embedding the clients (a field
// with a type but no name) gives the struct all their methods, so it satisfies engineClient without any code.
type engineClients struct {
	bookingv1connect.BookingServiceClient
	catalogv1connect.CatalogServiceClient
	inventoryv1connect.InventoryServiceClient
	pricingv1connect.PricingServiceClient
}
