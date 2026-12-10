# 0012: Booking core

- Status: accepted
- Date: 2026-12-10

## Context
A guest books in two moves: a **hold** claims cabins (and places on treks) for a short time while they enter
details, and **confirming** the hold turns it into a **booking**. Three things can go wrong. Two requests for the
last cabin arrive at the same moment, and each one sees a free cabin before the other writes (a *race*), so both
get it. A guest walks away, and their hold blocks cabins nobody uses. A client sends "confirm" and the answer gets
lost, so it tries again and the guest pays twice.

## Decision
1. **Inventory is counted, and checked in the same statement that changes it.** Each (voyage, cabin class) and
   each trek has one row with `capacity`, `held` and `booked`. Placing a hold is one SQL statement: add to `held`
   *only if* `capacity − held − booked` leaves room. Postgres locks a row while it changes it, so a second request
   for the same row waits, then checks again with the new numbers; if no row changed, the voyage is sold out. The
   counters change in the same transaction as the hold or booking they count. Unlike locking then counting, or retrying
   refused transactions, this needs no locking code of our own.
2. **Expired holds are released by the engine.** A background task in the engine releases expired holds every
   ~30 seconds, one transaction per hold. When several engine copies run, each skips holds another one is working
   on (`FOR UPDATE SKIP LOCKED`), so no hold is released twice. Releasing is a real change, not something reads
   skip over, so the counters stay right and the release can send its event (ADR 0013).
3. **Clients make idempotency keys.** For each action that creates something (placing a hold, confirming one),
   the client makes one key, usually a random UUID, and sends it again on every retry of that action: only the
   client knows that two requests are one action tried twice. The key is required, so no client forgets it
   unnoticed. The engine stores it on the row the action created, unique per customer, in the same transaction.
   The same key with the same request returns the first result; with a different request it is an error. REST
   carries it in the `Idempotency-Key` header, and every adapter passes it on unchanged.

## Consequences
- No overbooking holds for any number of engine copies, without locking code in Go.
- The counters must always change together with the rows they count; tests check that they match.
- An expired hold can block its cabins up to one interval (~30 s) longer than its expiry.
- A client that makes a new key per retry gets no protection; the API documentation says so. Confirming stays
  safe anyway, because a hold can be confirmed only once.
- Every call that places or confirms a hold needs the key, `curl` in demos included. A gateway that adds a
  missing key protects only its own retries.
- Phase 9's MCP hold and book tools take the idempotency key as a tool argument.
