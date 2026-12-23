// noStoreForCustomers: keeps answers with personal data out of every cache (ADR 0005).

package main

import (
	"net/http"

	"github.com/getkin/kin-openapi/routers"
)

// noStoreForCustomers wraps the API's addresses (next): every answer of an operation that needs a customer (one with
// a security entry in openapi.yaml) gets "Cache-Control: no-store", which forbids browsers, gateways and other caches
// to keep it. Errors get it too: a kept "not found" for one customer could be given to the customer whose booking it
// is. Going by the contract means a new operation can't be forgotten here.
func noStoreForCustomers(router routers.Router, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, _, err := router.FindRoute(r)
		// Security is a pointer: nil means the operation has no such entry, so it is open to everyone.
		if err == nil && route.Operation.Security != nil && len(*route.Operation.Security) > 0 {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r) // also for an unknown address (err is set): next answers that
	})
}
