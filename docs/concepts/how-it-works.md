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

## Words used for the technical parts
- **contract**: the exact description of an API. The engine's is in `proto/` (protobuf); the REST API's is
  `adapters/rest/openapi.yaml` (OpenAPI).
- **generated code**: Go code a tool writes from a contract or an SQL query
  ([Working on the code](../guides/develop.md#after-a-contract-or-sql-query-changes-generate-code-again)).
- **Connect**: how adapters call the engine: protobuf messages over ordinary HTTP.
- **stack**: what every program needs underneath (today only PostgreSQL), started by `task stack:up`; `task up`
  starts it and then the programs, each in its own container.
- **demo data** (seed): the voyages, starships and destinations loaded into the database. Dates count from today, so
  a demo always looks current.
- **Problem Details**: the REST API's error format ([RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)): JSON with
  `title`, `status` and `detail`.

The words of the story (voyage, port call, trek, …) are in the [glossary](../glossary.md).
