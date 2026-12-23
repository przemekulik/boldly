// checkRequests: every request is checked against openapi.yaml before the API's code sees it.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/google/uuid"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/przemekulik/boldly/adapters/rest"
)

// init runs once, when the program starts, before main (Go calls every init function by itself). It tells the
// checker how to recognise a UUID: OpenAPI names the "uuid" format, but the checker only checks formats it has
// been given a rule for, and without one a voyageId like "abc" would pass. The checker keeps its rules in one
// shared list, so this is done once for the whole program, not per check.
func init() {
	openapi3.DefineStringFormatValidator("uuid", openapi3.NewCallbackValidator(isUUID))
}

// isUUID accepts the standard 36-character form only (uuid.Parse alone also takes forms like "urn:uuid:…"). Its
// error is the reason the client reads, e.g. "voyageId: string doesn't match the format "uuid" (not a UUID)".
func isUUID(s string) error {
	if _, err := uuid.Parse(s); err != nil || len(s) != 36 {
		return errors.New("not a UUID")
	}
	return nil
}

// checkRequests wraps the API's addresses (next): each request is checked against openapi.yaml, its address, its
// method and its inputs with the rules written there (e.g. pageSize at least 0), before next sees it. So every rule
// in the contract is enforced, also ones the generated code doesn't check, and a broken request never reaches the
// engine, whose answers would use its own names (page_size) instead of the API's (pageSize).
//
// A request that fails gets a Problem Details answer:
//   - an address the API doesn't have: 404;
//   - an address it has, with a method it doesn't (e.g. POST /v1/voyages): 405, with the allowed ones in Allow;
//   - inputs that break a rule: 400, saying which input and which rule;
//   - a body over 1 MB: 413; one that takes too long to arrive: 408.
//
// Around the check, noStoreForCustomers (no_store.go) uses the same contract to keep personal data out of caches.
func checkRequests(next http.Handler) http.Handler {
	doc := loadOpenAPI()
	router, err := gorillamux.NewRouter(doc) // finds which operation of the contract a request is for
	if err != nil {
		panic("openapi.yaml has addresses that can't be routed: " + err.Error()) // see loadOpenAPI for why panic
	}

	check := nethttpmiddleware.OapiRequestValidatorWithOptions(doc, &nethttpmiddleware.Options{
		// Who the caller is (the security schemes in openapi.yaml) is not checked here: the engine decides and
		// answers "unauthenticated" (401). Without a function here the checker would refuse every such request.
		// shortcut: until sign-in exists, there is nothing to check (#20).
		Options: openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
			switch {
			case errors.Is(err, routers.ErrMethodNotAllowed):
				w.Header().Set("Allow", strings.Join(allowedMethods(router, r), ", "))
				writeProblem(w, http.StatusMethodNotAllowed, r.Method+" is not allowed at "+r.URL.Path)
			case opts.MatchedRoute == nil: // no operation in the contract has this address
				writeProblem(w, http.StatusNotFound, "nothing exists at "+r.URL.Path)
			case bodyTooLarge(err):
				writeProblem(w, http.StatusRequestEntityTooLarge, "the request body is larger than 1 MB")
			case errors.Is(err, os.ErrDeadlineExceeded): // the server's ReadTimeout (main.go) passed
				writeProblem(w, http.StatusRequestTimeout, "the request took too long to arrive")
			case brokenRequest(err):
				writeProblem(w, http.StatusBadRequest, inputProblem(err))
			default:
				writeProblem(w, opts.StatusCode, inputProblem(err))
			}
		},
	})
	return noStoreForCustomers(router, limitBody(refuseBrokenText(check(next))))
}

// maxBodyBytes is the largest request body the adapter reads: 1 MB, far more than any real request needs. The check
// against openapi.yaml keeps the whole body in memory, so without a limit one huge request could use it all up.
const maxBodyBytes = 1 << 20 // 1 shifted left by 20 bits: 1,048,576

// limitBody stops reading a request's body after maxBodyBytes. Reading then fails with *http.MaxBytesError, which
// checkRequests answers with 413.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// bodyTooLarge reports whether err means that limitBody stopped the reading.
func bodyTooLarge(err error) bool {
	_, ok := errors.AsType[*http.MaxBytesError](err)
	return ok
}

// brokenRequest reports whether err is about the request itself. The status the checker suggests can't be used for
// that: it reads the body as part of its sign-in check, so when reading fails, it suggests 401.
func brokenRequest(err error) bool {
	_, ok := errors.AsType[*openapi3filter.RequestError](err)
	return ok
}

// refuseBrokenText answers 400 to a request whose Idempotency-Key or query isn't valid UTF-8, the encoding of all text
// in the API, before next sees it. openapi.yaml has no rule for it, and the engine client can't send such text: without
// this check, the client's mistake would become our 500. Bodies need no check: the JSON decoder replaces broken
// characters, and everything in an address has a stricter format.
func refuseBrokenText(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !utf8.ValidString(r.Header.Get("Idempotency-Key")) {
			writeProblem(w, http.StatusBadRequest, "Idempotency-Key is not valid UTF-8 text")
			return
		}
		for name, values := range r.URL.Query() {
			if slices.ContainsFunc(values, func(v string) bool { return !utf8.ValidString(v) }) {
				writeProblem(w, http.StatusBadRequest, fmt.Sprintf("%q is not valid UTF-8 text", name))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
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
// least 0" or "cabins.0.cabins: number must be at least 1" for a field inside the body. The checker's full message
// also prints the rule itself, which the client already has in openapi.yaml.
func inputProblem(err error) string {
	reqErr, ok := errors.AsType[*openapi3filter.RequestError](err)
	if !ok {
		return "the request is not valid"
	}
	name := "the request body" // the checker names a parameter, or nothing when the problem is in the body
	if reqErr.Parameter != nil {
		name = reqErr.Parameter.Name
	}
	if errors.Is(err, openapi3filter.ErrInvalidRequired) {
		return name + " is missing"
	}
	if schemaErr, ok := errors.AsType[*openapi3.SchemaError](err); ok {
		// In the body, the path to the field that broke the rule, e.g. [cabins 0 cabins] for the first claim's
		// cabins; empty when the rule is about the body as a whole.
		if path := schemaErr.JSONPointer(); reqErr.Parameter == nil && len(path) > 0 {
			name = strings.Join(path, ".")
		}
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
