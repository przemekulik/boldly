// Live: the handler that says whether the program is alive at all.

package health

import "net/http"

// Live returns a handler that always answers 200 "alive". It checks nothing on purpose: if the program can answer,
// it is alive. Kubernetes (phase 4) restarts a copy whose /livez stops answering, for example because it is stuck.
// Checking Postgres here would be wrong: Kubernetes would restart every engine copy whenever Postgres is down, and
// a restart can't fix Postgres (ADR 0015 rule 1).
func Live() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("alive\n"))
	})
}
