# 0015: Health checks

- Status: accepted
- Date: 2026-12-17

## Context
Programs start in an order: the engine needs Postgres, the REST adapter needs the engine. Compose can wait for
another container before starting one, but only for "started" unless the container reports that it is **healthy**.
Docker learns that by running a command inside the container every few seconds: exit 0 means healthy. From phase 4,
Kubernetes asks the same question itself, over HTTP, and stops sending traffic to a copy that says no.

By the end of the plan there are programs in Go, Rust and TypeScript (ADR 0001), so the rule must not depend on a
language. Our images hold only the program (ADR 0011): no shell and no `curl` to run a check with.

## Decision
1. **Every program answers two addresses itself**, on its own port:
   - `GET /readyz` ("can I work right now?"): `200` or `503`. The answer never says what failed: the caller only
     needs yes or no, and an error text can reveal our insides (a database address).
   - `GET /livez` ("am I alive at all?"): `200` whenever the program can answer. Only Kubernetes uses it, to restart
     a stuck copy.
2. **Readiness checks only what the program itself owns**, never another Boldly program. The engine checks Postgres
   (one ping, at most 1 second). The REST adapter checks nothing: when the engine is down it already answers `503`
   to each request (issue #4). If adapters checked the engine, one engine outage would mark every adapter not ready,
   and nothing would answer clients at all.
3. **In compose, the program asks itself**: Docker runs the program's own file with the word `healthcheck`. That
   copy reads the settings as usual (it needs only the port), asks the running copy at `127.0.0.1:<port>/readyz`,
   and exits 0 or 1. It never connects to the database. It costs a few milliseconds and needs nothing added to the
   image.
4. **In Kubernetes** (phase 4) the probes call `/readyz` and `/livez` over HTTP directly; the `healthcheck` command
   is not used there.
5. **Health calls stay out of the access log** (ADR 0007): they come every few seconds and would bury the real
   requests.
6. **Go programs share one implementation**, `internal/health`, as they share `internal/telemetry`. Programs in
   other languages follow rules 1–3 in their own code.

## Consequences
- `depends_on: condition: service_healthy` in compose: REST starts only once the engine can reach Postgres.
- Every new program, in any language, must answer `/readyz` and `/livez` and offer a way for Docker to ask, before
  compose can wait for it.
- A ready adapter can still fail requests while the engine is down; clients see that as `503` per request, not as
  a missing adapter.
- Phase 4 gets the probes for free: the addresses already exist.
