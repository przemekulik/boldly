# 0003: Monorepo layout and a single Go module

- Status: accepted (amended 2026-12-07: shared Go code in `internal/`; 2026-12-10: `demo/`)
- Date: 2026-11-18

## Context
ADR 0001 chose a monorepo with one engine and several adapters in three languages (Go, Rust, TypeScript).
We need a predictable place for each module, and a way to organise the Go code
(engine, rest, realtime, events and the shared generated protobuf code).

## Decision
Top-level layout:

```
proto/              protobuf contract (Buf), engine <-> adapters
gen/go/             Go code generated from proto/ (committed; see ADR 0005)
internal/           Go code shared by the Go programs (e.g. telemetry)
engine/             Go: domain modules (catalog, inventory, booking, customer, pricing, partners, operations)
adapters/<style>/   one folder per API style: rest, graphql, mcp, realtime, events
ui/<app>/           React SPAs: web, ops
deploy/             compose/ and k8s/ (Kustomize, Argo CD)
demo/               preparing demos: reset (ADR 0014), later the demo kit (load tests, gateway scripts)
docs/               plan, glossary, ADRs
```

- Folders are created in the phase that needs them, not up front.
- **One Go module** at the repo root: `github.com/przemekulik/boldly`.
  Each Go service is a `main` package (e.g. `engine/cmd/engine`, `adapters/rest/cmd/rest`) built into its own image.
- Engine domain code lives under `engine/internal/` (e.g. `engine/internal/catalog`). Go's compiler then
  refuses any import of it from outside `engine/`, so adapters can only reach the engine through the protobuf contract.
- Go code that several Go programs use (e.g. logging) lives in `internal/<package>` at the repo root, e.g.
  `internal/telemetry`. Any Go code in the repo can import it; Go's compiler refuses imports from outside the repo.
  One copy means a fix reaches every program; code that only looks alike (settings, start-up) stays in each program.
- Rust and TypeScript modules keep their own native manifests (`Cargo.toml`, `package.json`) in their folders.

## Consequences
- Shared generated protobuf code is a plain import; no extra module or `go.work`.
- One `go test ./...` covers all Go code, and one dependency set means one place to bump versions.
- All Go services share dependency versions. Acceptable for a demo platform; revisit only if a service needs a conflicting version.
- Images are still built per service; CI path filters decide which ones to rebuild.
