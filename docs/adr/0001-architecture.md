# 0001: Rewrite NodeTours as Boldly with an engine + adapters architecture

- Status: accepted (amended 2026-12-10: three audiences for engine calls; adapters follow the engine in the same phase)
- Date: 2026-11-18

## Context
NodeTours was the earlier version of this demo app: Express, MongoDB, REST + GraphQL in one process. It no longer fits what the demos need:
- Business logic is duplicated per protocol.
- State is global (an in-memory booking ID counter), so it can't run as more than one replica.
- There is no validation, and error paths never send a response.
- Its dependencies (Apollo 3, Node 14) are EOL.

The new app needs to:
- be vendor-neutral, for API-management and AI-gateway before/after demos
- have pluggable, independently scalable API layers (REST, GraphQL, MCP, events, realtime, …)
- be headless, with a professional pluggable UI
- use minimal, memory-safe runtimes
- support GitOps
- be resettable between customer demos

## Decision
- **Rewrite in a new repo.** From NodeTours, keep only the domain idea, the locale support and the seed-data inspiration.
- **The engine is split from the adapters.**
  - The Go engine is a modular monolith. It is the only component that touches PostgreSQL, and it exposes a protobuf/Connect contract.
  - Each API style is a stateless adapter with its own image.
  - Because the engine already speaks gRPC, a gateway can publish it as an extra API style.
  - **Engine calls serve three audiences**, each a separate API (its own services in the contract, and in an adapter its own path and specification): **public** (guests and partners), **ops** (staff running the business, through the ops UI) and **admin** (running the demo platform, e.g. reset). Every adapter offers all public and ops calls, added in the same phase as the engine call; admin calls only where they are needed.
- **PostgreSQL** (CloudNativePG) replaces MongoDB. It gives us transactions (no overbooking), JSONB for localized text, pgvector later, and an outbox table for events.
- **Languages are chosen per module:**
  - Go for the engine, REST, realtime and events
  - Rust for the GraphQL adapter
  - TypeScript for MCP and the UIs
- **Events** are CloudEvents, documented with AsyncAPI, published via Watermill. The broker is a config choice, decided in phase 8.
- **Identity:** Keycloak. Adapters use `BOLDLY_<ADAPTER>_AUTH_MODE=app|gateway|off` so auth can move from the app into the gateway during a demo.
- **Observability:** OpenTelemetry sent to Grafana LGTM. Dashboards ship as code and replace a custom "API inspector".
- **Delivery:** monorepo, GitHub Actions → GHCR (cosign, SBOM, Trivy), Argo CD on kind with Kustomize, and docker compose as the fallback.
- **Story:** "Boldly", an original Star Trek-inspired universe that uses no Paramount names or marks. Gateway demos count as commercial use, even when they're private.

## Consequences
- Adding an API style means adding one adapter. No business logic gets duplicated.
- Each new public or ops call in the engine means work in every adapter that exists, in the same phase.
- A gateway can publish each audience's API to its own users, e.g. the ops API only to staff.
- There are more moving parts than in a monolith. Early phases deliberately stay minimal: engine + REST + compose first, and east-west security comes last.
- The polyglot stack (Go/Rust/TS) shows a realistic, mixed estate in demos. The cost is more toolchains to install and pin (via `mise`).
- Anything internal to the cluster can bypass the gateway until phase 12. That gap is intentional and can be demoed.
