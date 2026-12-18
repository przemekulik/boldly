// withCustomer and callerHeaders: how the customer a client names reaches the engine. withCustomer reads it from
// the client's request into the request's context; callerHeaders copies it from there onto every engine call,
// together with Boldly-Via (the header names and their meaning: internal/caller).

package main

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/internal/caller"
)

// customerKey is the key the customer's ID is stored under in a context. A context holds values under keys of any
// type; a type of our own that no other package can name means no other package can read or overwrite our value
// by accident (the convention in the context package's documentation).
type customerKey struct{}

// withCustomer wraps the API's addresses (next): it puts the customer the client's Boldly-Customer-Id header names
// into the request's context, where callerHeaders finds it when a handler calls the engine. The generated code
// passes that context to every handler, but not the header itself. A missing header leaves the context as it is;
// the engine then answers "unauthenticated" for any call that needs a customer.
//
// shortcut: the ID is whatever the client claims, unchecked, until sign-in exists; then this reads it from the
// verified token instead, and callerHeaders stays as it is (#20).
func withCustomer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get(caller.CustomerHeader); id != "" {
			// A context can't be changed, only extended: WithValue makes a new one holding the old one plus our
			// value, and WithContext a copy of the request that carries it.
			r = r.WithContext(context.WithValue(r.Context(), customerKey{}, id))
		}
		next.ServeHTTP(w, r)
	})
}

// callerHeaders is a Connect interceptor: code the engine clients run around every call they make (main.go
// installs it). It sets the call's caller headers: Boldly-Via is always "rest", and Boldly-Customer-Id is the
// customer withCustomer put into the context, if there is one. So no handler has to remember them.
func callerHeaders() connect.UnaryInterceptorFunc {
	// The layers: callerHeaders returns the interceptor, a function that is given the call itself (next) and
	// returns a new call that sets the headers first and then makes the original call.
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set(caller.ViaHeader, caller.ViaREST)
			// .(string) asks "is the value a string?"; ok is false when there is no value under the key.
			if id, ok := ctx.Value(customerKey{}).(string); ok {
				req.Header().Set(caller.CustomerHeader, id)
			}
			return next(ctx, req)
		}
	}
}
