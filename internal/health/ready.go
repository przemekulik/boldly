// Ready: the handler that says whether the program can serve requests right now.

package health

import (
	"context"
	"net/http"
	"time"
)

// checkTimeout is how long check may take before the answer is "not ready". A check that is this slow means the
// program could not serve real requests in time either.
const checkTimeout = time.Second

// Ready returns a handler that runs check and answers 200 "ready" when it returns nil, otherwise 503 "not ready".
// Each program passes its own check from its newHandler (see doc.go): the engine passes pool.Ping (is Postgres
// reachable?); the REST adapter passes nil, because it owns nothing to check, so it is ready as soon as it answers
// at all. Checking other Boldly programs is not a check's job (ADR 0015 rule 2).
//
// The answer never says what failed: the caller only needs yes or no, and an error text could tell a stranger
// about our insides (e.g. the database's address).
func Ready(check func(context.Context) error) http.Handler {
	// http.HandlerFunc turns the function below into an http.Handler, the type a router accepts.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		// A program with something to check (the engine: Postgres) goes through this block. A program with nothing
		// to check (the REST adapter: check is nil) skips it and answers "ready" below.
		if check != nil {
			// A ctx that ends after checkTimeout (or sooner, if the caller hangs up); check gives up when it ends.
			ctx, cancel := context.WithTimeout(r.Context(), checkTimeout)
			// defer runs cancel when this function returns, whichever way: it frees the timer behind ctx.
			defer cancel()
			// For the engine, check(ctx) is pool.Ping(ctx): one round trip to Postgres.
			if err := check(ctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("not ready\n"))
				return
			}
		}
		_, _ = w.Write([]byte("ready\n")) // no WriteHeader: the first Write sends 200
	})
}
