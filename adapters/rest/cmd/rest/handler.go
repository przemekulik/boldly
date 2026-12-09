// newHandler: the adapter's router, which decides which code answers which address, wrapped in the access log.

package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/adapters/rest"
	"github.com/przemekulik/boldly/adapters/rest/internal/api"
	"github.com/przemekulik/boldly/gen/go/boldly/catalog/v1/catalogv1connect"
	"github.com/przemekulik/boldly/internal/telemetry"
)

// newHandler builds the router: the API's own addresses come from the generated code (internal/api), which calls
// server's methods; around them it adds the OpenAPI file and a Problem Details answer for unknown addresses.
// logger has no "kind" yet: each part adds its own. engine is the engine's client, which server's methods use.
func newHandler(logger *slog.Logger, engine catalogv1connect.CatalogServiceClient) http.Handler {
	appLogger := logger.With("kind", "app")
	mux := http.NewServeMux()

	// The contract itself, so gateways and tools can fetch it from the running adapter.
	mux.HandleFunc("GET /v1/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(rest.OpenAPI)
	})

	// Any address not registered here: a 404 in the same error format as the rest of the API.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusNotFound, "nothing exists at "+r.URL.Path)
	})

	// The API's addresses (GET /v1/voyages, GET /v1/voyages/{id}). The generated code reads and checks the inputs,
	// calls server's methods and writes their answers. Its defaults for failures are plain text, so each failure
	// gets our Problem Details answer instead:
	//   - inputs it can't read (e.g. an id that isn't a UUID): 400, saying what was wrong;
	//   - an unavailable engine: 503 so clients know they can retry later;
	//   - other server method failures: 500 without internal details.
	// Both server failures are logged.
	badRequest := func(w http.ResponseWriter, _ *http.Request, err error) {
		// The generated message names Go types ("error unmarshaling 'abc' text as *uuid.UUID"), which tell the
		// client about our code, not about their request; say which input was wrong instead.
		detail := "the request is not valid"
		if invalid, ok := errors.AsType[*api.InvalidParamFormatError](err); ok {
			detail = invalid.ParamName + " is not in the format the API describes"
		}
		writeProblem(w, http.StatusBadRequest, detail)
	}
	responseError := func(w http.ResponseWriter, r *http.Request, err error) {
		appLogger.ErrorContext(r.Context(), "request failed", "error", err)
		if connect.CodeOf(err) == connect.CodeUnavailable {
			writeProblem(w, http.StatusServiceUnavailable, "the engine is temporarily unavailable")
			return
		}
		writeProblem(w, http.StatusInternalServerError, "internal error")
	}
	strict := api.NewStrictHandlerWithOptions(server{engine: engine}, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  badRequest,
		ResponseErrorHandlerFunc: responseError,
	})
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: badRequest})

	return telemetry.WithAccessLog(mux, logger)
}

// writeProblem writes an error answer as Problem Details (RFC 9457), the format openapi.yaml promises.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	problem := api.Problem{Title: http.StatusText(status), Status: status, Detail: &detail}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem)
}
