# 0005: Protobuf contract conventions

- Status: accepted (amended 2026-12-17: service names show their audience; amended 2026-12-23: reads of
  personal data are never cached)
- Date: 2026-11-18

## Context
ADR 0001 made a protobuf/Connect contract the only interface between the engine and the adapters.
We need rules for where it lives, how it evolves and how code is generated from it.

## Decision
- **Layout:** `.proto` files live in `proto/`, one folder per package: `proto/boldly/<context>/v1/`.
  One package per bounded context from the glossary (`boldly.catalog.v1`, later `boldly.booking.v1`, …).
- **Audiences (ADR 0001):** a service serves one audience, and its name says which. Public services have no
  suffix (`InventoryService`); ops and admin services in the same package end in `OpsService` / `AdminService`
  (`InventoryOpsService`). A gateway can then publish each audience by service name, and adding an ops service
  never renames a public one.
- **Tooling:** Buf. `buf lint` with the `STANDARD` rules; `buf breaking` with the `FILE` rules once CI exists.
- **Evolution:** within a version only additive changes. A committed field's **name and number are frozen**;
  to fix a field, add a new one and mark the old one `deprecated = true`. Breaking changes mean a new `v2` package.
- **Read-only RPCs** get `option idempotency_level = NO_SIDE_EFFECTS`, so Connect serves them over HTTP GET (cacheable, safe to retry).
  **Reads of personal data don't get it, and are never cached:** each one is audited (ADR 0007), and an answer from a
  cache never reaches the engine, so it would leave no record. A cache could also give one customer's data to
  another. Adapters tell caches the same in their own API style; REST answers these reads with
  `Cache-Control: no-store`.
- **List RPCs paginate from day one** (`page_size`, `page_token`, `next_page_token`).
- **Go code generation:** `task gen` runs `buf generate` with local plugins (`protoc-gen-go`, `protoc-gen-connect-go`)
  pinned in `mise.toml`. Buf's managed mode sets `go_package`, so `.proto` files contain no Go-specific options.
- **Generated Go code is committed** in `gen/go/` and marked `linguist-generated` in `.gitattributes`.
- Rust and TypeScript generate their own code inside their modules (phases 7 and 9).

## Consequences
- `go build` and Dockerfiles need no Buf or plugins; the repo builds from a plain checkout.
- Contract changes show up in review as both `.proto` and generated diffs.
- Plugin versions in `mise.toml` and runtime versions in `go.mod` must be bumped together.
- Forgetting `task gen` leaves stale code; CI will check that `gen/` is up to date.
