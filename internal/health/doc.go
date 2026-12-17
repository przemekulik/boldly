// Package health answers the question "can this program do its job right now?" the same way in every Boldly Go
// program (ADR 0015), so compose (and later Kubernetes) can wait for a program before starting what depends on it.
//
// The package doesn't run by itself: each program (engine, REST adapter, later the others) adds its handlers to
// its own router in its newHandler, and hands in what it must check, e.g.
//
//	engine: root.Handle("GET /readyz", health.Ready(pool.Ping)) // ready when Postgres answers
//	REST:   root.Handle("GET /readyz", health.Ready(nil))       // nothing to check: ready once running
//	both:   root.Handle("GET /livez", health.Live())            // alive whenever it answers
//
// Each program answers only for itself; compose asks each container separately.
package health
