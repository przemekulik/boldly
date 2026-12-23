# How Boldly works

For anyone curious: what Boldly's programs are, the words used for them, and how a request travels through them.
Back to [all pages](../README.md).

## The programs
- **engine**: holds all business logic, and is the only program that uses the database
  ([engine/README.md](../../engine/README.md)).
- **adapter**: a small program that offers the engine in one API style. It keeps no data and makes no business
  decisions; it only translates. Today there is one, REST ([adapters/rest/README.md](../../adapters/rest/README.md));
  GraphQL, MCP, realtime and events follow ([plan](../PLAN.md)).
- Later, two web apps (`web` for guests, `ops` for staff) use the adapters like any other client.

## A request's journey
```
client: curl, a REST client app, later the web apps
   │   REST:     GET /v1/voyages
   ▼
REST adapter   127.0.0.1:8081   reads the request, asks the engine, translates the answer
   │   Connect:  POST /boldly.catalog.v1.CatalogService/ListVoyages
   ▼
engine         127.0.0.1:8080   checks the request, reads the database, builds the answer
   │   SQL
   ▼
PostgreSQL     127.0.0.1:5432   in Docker
```

Each program writes one log line per request (`"kind":"access"`). A request that passes through both programs has
the same `trace_id` in both lines, so you can follow it ([ADR 0007](../adr/0007-logging-and-audit.md)).

## From a hold to a booking
Booking takes two steps, so that a guest can fill in the details without losing the cabin:

1. **Hold:** the engine keeps the cabins, and places on shore excursions, for 15 minutes at a fixed price. It counts
   what is left in the same step, so the last cabin can't go to two guests ([ADR 0012](../adr/0012-booking-core.md)).
2. **Confirm:** the hold becomes a booking with the travellers' names, at the hold's prices
   ([ADR 0017](../adr/0017-confirming-a-hold.md), [ADR 0020](../adr/0020-prices-and-currencies.md)).

A hold that isn't confirmed in time expires, and the engine puts what it held back on sale. A booking can be cancelled
until the ship leaves ([ADR 0018](../adr/0018-cancelling-a-booking.md)).

With each change, the engine saves two more things, together with it or not at all:
- an **audit record**: who did what, and when. Reading a hold or a booking is recorded too
  ([ADR 0007](../adr/0007-logging-and-audit.md));
- an **event** that says what happened, for other programs. They wait in a table, the outbox, until phase 8 publishes
  them ([ADR 0013](../adr/0013-events-outbox.md)).

## Words used for the technical parts
- **contract**: the exact description of an API. The engine's is in `proto/` (protobuf); the REST API's is
  `adapters/rest/openapi.yaml` (OpenAPI).
- **generated code**: Go code a tool writes from a contract or an SQL query
  ([Working on the code](../guides/develop.md#after-a-contract-or-sql-query-changes-generate-code-again)).
- **Connect**: how adapters call the engine: protobuf messages over ordinary HTTP.
- **stack**: what every program needs underneath (today only PostgreSQL), started by `task stack:up`; `task up`
  starts it and then the programs, each in its own container.
- **demo data** (seed): the voyages, prices, customers and so on loaded into the database. Dates count from today, so a
  demo always looks current. There are two sets, called scenario packs: `baseline`, where everything is free, and
  `peak-season`, where ships are nearly full ([Tasks](../reference/tasks.md#demo-data-demo)).
- **Problem Details**: the REST API's error format ([RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)): JSON with
  `title`, `status` and `detail`.

The words of the story (voyage, port call, trek, …) are in the [glossary](../glossary.md).
