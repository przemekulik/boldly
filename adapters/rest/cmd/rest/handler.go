// newHandler: the adapter's router, which decides which code answers which address; all but health calls go
// through the access log.

package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/przemekulik/boldly/adapters/rest"
	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	"github.com/przemekulik/boldly/internal/health"
	"github.com/przemekulik/boldly/internal/telemetry"
)

// newHandler builds the router: the API's own addresses come from the generated code (internal/api), which calls
// server's methods, behind a check of every request against openapi.yaml (request_check.go); beside them it serves
// the OpenAPI file, and in front of everything the health addresses, which skip the access log.
// logger has no "kind" yet: each part adds its own. engine is the engine's clients, which server's methods use.
func newHandler(logger *slog.Logger, engine engineClient) http.Handler {
	appLogger := logger.With("kind", "app")
	mux := http.NewServeMux()

	// The contract itself, so gateways and tools can fetch it from the running adapter.
	mux.HandleFunc("GET /v1/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(rest.OpenAPI)
	})

	// Every other request goes to the API's addresses, after the check against openapi.yaml, which also answers
	// unknown addresses (404) and wrong methods (405), with the client's customer in its context
	// (caller_headers.go) and its language wishes in one header (language.go).
	apiMux := http.NewServeMux()
	mux.Handle("/", checkRequests(withCustomer(joinLanguageHeaders(apiMux))))

	// The API's addresses (GET /v1/voyages, GET /v1/voyages/{id}, GET /v1/voyages/{id}/availability). The
	// generated code reads and checks the inputs, calls server's methods and writes their answers. Its defaults for
	// failures are plain text, so each failure gets our Problem Details answer instead:
	//   - inputs it can't read: 400, saying which. A safety net only: the check before it already refuses every
	//     input that breaks openapi.yaml, UUIDs included;
	//   - an error returned by one of server's methods: our side's problem, so no details for the client, and the
	//     error to our log; 503 if the engine could not be reached, 504 if it answered too late (for both, trying
	//     again later can work), else 500;
	//   - unless the client hung up first: then nobody is waiting for an answer, and nothing is broken.
	badRequest := func(w http.ResponseWriter, _ *http.Request, err error) {
		// The generated message names Go types ("error unmarshaling 'abc' text as *uuid.UUID"), which tell the
		// client about our code, not about their request; say which input was wrong instead.
		detail := "the request is not valid"
		if invalid, ok := errors.AsType[*api.InvalidParamFormatError](err); ok {
			detail = invalid.ParamName + " is not in the format the API describes"
		}
		writeProblem(w, http.StatusBadRequest, detail)
	}
	internalError := func(w http.ResponseWriter, r *http.Request, err error) {
		// r.Context() ends when the client hangs up: its Err() is then not nil.
		if r.Context().Err() != nil {
			appLogger.InfoContext(r.Context(), "client left before the answer was ready", "error", err)
			w.WriteHeader(statusClientClosedRequest) // only for the access log; the client is gone
			return
		}
		appLogger.ErrorContext(r.Context(), "request failed", "error", err)
		switch {
		case engineUnavailable(err):
			writeProblem(w, http.StatusServiceUnavailable, "the service is unavailable; try again later")
		case engineTooSlow(err):
			writeProblem(w, http.StatusGatewayTimeout, "the service took too long to answer; try again later")
		default:
			writeProblem(w, http.StatusInternalServerError, "internal error")
		}
	}
	strict := api.NewStrictHandlerWithOptions(server{engine: engine}, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  badRequest,
		ResponseErrorHandlerFunc: internalError,
	})
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{BaseRouter: apiMux, ErrorHandlerFunc: badRequest})

	// root comes first: health calls go straight to their handler, every other request through the access log to
	// mux. Health calls stay out of the access log because compose asks every few seconds (ADR 0015 rule 5), and out
	// of the check against openapi.yaml, which doesn't list them.
	// shortcut: nothing counts health calls yet, so a flood would go unnoticed (#17).
	root := http.NewServeMux()
	// nil: the adapter owns nothing to check; when the engine is down it answers 503 to each API request instead.
	root.Handle("GET /readyz", health.Ready(nil))
	root.Handle("GET /livez", health.Live()) // alive whenever it answers; only Kubernetes asks (phase 4)
	root.Handle("/", telemetry.WithAccessLog(mux, logger))
	return root
}

// statusClientClosedRequest is the status the access log shows when the client hung up before the answer was ready.
// It is not an HTTP standard (no client ever receives it), but 499 is the number widely used for this, first by nginx.
const statusClientClosedRequest = 499

// writeProblem writes an error answer as Problem Details (RFC 9457), the format openapi.yaml promises.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	problem := api.Problem{Title: http.StatusText(status), Status: status, Detail: &detail}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem)
}
