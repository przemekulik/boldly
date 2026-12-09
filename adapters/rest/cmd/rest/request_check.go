// checkRequests: every request is checked against openapi.yaml before the API's code sees it.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/przemekulik/boldly/adapters/rest"
)

// checkRequests wraps the API's addresses (next): each request is checked against openapi.yaml, its address, its
// method and its inputs with the rules written there (e.g. pageSize at least 0), before next sees it. So every rule
// in the contract is enforced, also ones the generated code doesn't check, and a broken request never reaches the
// engine, whose answers would use its own names (page_size) instead of the API's (pageSize).
//
// A request that fails gets a Problem Details answer:
//   - an address the API doesn't have: 404;
//   - an address it has, with a method it doesn't (e.g. POST /v1/voyages): 405, with the allowed ones in Allow;
//   - inputs that break a rule: 400, saying which input and which rule.
func checkRequests(next http.Handler) http.Handler {
	doc := loadOpenAPI()
	router, err := gorillamux.NewRouter(doc) // finds which operation of the contract a request is for
	if err != nil {
		panic("openapi.yaml has addresses that can't be routed: " + err.Error()) // see loadOpenAPI for why panic
	}

	check := nethttpmiddleware.OapiRequestValidatorWithOptions(doc, &nethttpmiddleware.Options{
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
			switch {
			case errors.Is(err, routers.ErrMethodNotAllowed):
				w.Header().Set("Allow", strings.Join(allowedMethods(router, r), ", "))
				writeProblem(w, http.StatusMethodNotAllowed, r.Method+" is not allowed at "+r.URL.Path)
			case opts.MatchedRoute == nil: // no operation in the contract has this address
				writeProblem(w, http.StatusNotFound, "nothing exists at "+r.URL.Path)
			default:
				writeProblem(w, opts.StatusCode, inputProblem(err))
			}
		},
	})
	return check(next)
}

// loadOpenAPI reads openapi.yaml, which is built into the program (rest.OpenAPI).
//
// It panics if the file can't be read, like regexp.MustCompile does for a broken pattern: the file is fixed when
// the program is built and checked by task lint, so a failure here is a mistake in the build, not a situation the
// running adapter could handle. The tests, which all build the router, would fail first.
func loadOpenAPI() *openapi3.T {
	doc, err := openapi3.NewLoader().LoadFromData(rest.OpenAPI)
	if err != nil {
		panic("openapi.yaml can't be read: " + err.Error())
	}
	doc.Servers = nil // match requests by path only: the host names a client uses differ from setup to setup
	return doc
}

// inputProblem says, in the API's own names, which input broke which rule, e.g. "pageSize: number must be at
// least 0". The checker's full message also prints the rule itself, which the client already has in openapi.yaml.
func inputProblem(err error) string {
	reqErr, ok := errors.AsType[*openapi3filter.RequestError](err)
	if !ok || reqErr.Parameter == nil {
		return "the request is not valid"
	}
	name := reqErr.Parameter.Name
	if schemaErr, ok := errors.AsType[*openapi3.SchemaError](err); ok {
		return name + ": " + schemaErr.Reason // a rule in the contract, e.g. a minimum
	}
	return name + " is not in the format the API describes" // e.g. text where a number belongs
}

// allowedMethods lists the methods the contract has for r's address, for the Allow line of a 405 answer.
func allowedMethods(router routers.Router, r *http.Request) []string {
	var allowed []string
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		try := r.Clone(r.Context()) // a copy, so r itself is not changed
		try.Method = method
		if _, _, err := router.FindRoute(try); err == nil {
			allowed = append(allowed, method)
		}
	}
	return allowed
}
