# 0014: Demo reset

- Status: accepted (amended 2026-12-23: every other pack adds to `baseline`)
- Date: 2026-12-10

## Context
Every customer demo must start from the same known state, with voyages in the future (ADR 0001). A demo changes
that state: holds, bookings, audit records, outbox rows, and sometimes a table changed by hand to show something.
The data is loaded from **scenario packs**: named seed files such as `baseline`. Emptying the tables one by one
from a list in a seed file breaks silently when a new table is missing from the list: after a reset, yesterday's
demo bookings would still be there.

## Decision
1. **`task demo:reset [pack]` rebuilds the schema.** It drops the `public` schema with all its tables, runs every
   migration from the first, and loads the pack (`baseline` when none is named). Nothing can be forgotten, because
   nothing survives, and changes made by hand during a demo are undone too.
2. **A table that must survive a reset lives in its own schema**, which reset leaves alone. There is none yet; the
   first likely one is the AI search data of phase 9, which is slow and costly to compute again.
3. **Database users survive.** They belong to the Postgres server, not to a schema; their permissions on the
   tables come back with the migrations. Reset runs as the owner, `boldly`, because only the owner may drop the
   schema.
4. **Packs are deterministic:** fixed IDs, so demo scripts can rely on them, and dates relative to today (or to
   `TODAY=YYYY-MM-DD`). A pack writes its rows directly as data that already existed, so it creates no audit
   records and no events.
5. **Every other pack adds to `baseline`.** Reset loads `baseline` first and then the named pack, which holds only what
   is different. A new voyage or price is then written once and is in every pack, and an ID means the same thing in all
   of them.

## Consequences
- A reset takes seconds, a little more with each migration.
- A change to `baseline` can break a pack that builds on it, so each pack needs a test that loads it.
- A running engine still holds connections to the old tables; reset must make sure it recovers, or restart it.
- Phase 4 runs reset as a Kubernetes Job, which needs the owner's password as a secret.
- Later phases add their own state to the same task: the broker's queues (phase 8), the Keycloak realm (phase 6).
