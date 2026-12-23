# NodeTours → next-gen demo platform: proposal + roadmap

## Context
NodeTours (archived) is a ~1.3k-line Express app: cruises/rooms/customers/bookings in MongoDB, REST + GraphQL in one process, 4 locales. It was built as a fictional tour operator for API demos. The goal is a version that can be extended over time: a 3-tier demo platform that is vendor-neutral for API-management and AI-gateway "before/after" demos, has pluggable API layers that each scale on their own, a headless core with a professional pluggable UI, minimal and memory-safe runtimes, GitOps.

**Verdict on the old code: rewrite, in a new repo.** Logic is duplicated per protocol (`data/*.js` has a GQL copy and a REST copy of every query). State is global (`db` and `globalThis.maxBookingID`, so it breaks with more than one replica). There's no validation, error paths never respond, and Apollo 3 / Node 14 are EOL. **Keep:** the domain idea, the seed data (`data/init/*.json`) as inspiration, the locale idea, and the OpenAPI specs in `api/` as a reference for v1 REST resources.

---

## TL;DR architecture

```
              ┌──────── consumers: public UI · ops UI · partners (B2B) · AI agents ────────┐
              │                  (any API gateway / AI gateway slots in here)              │
   ┌──────────┴───┬─────────────┬─────────────┬──────────────┬───────────────┐
   │ rest (Go)    │ graphql     │ mcp (TS)    │ realtime (Go)│ events (Go)   │  ← stateless ADAPTERS
   │ OpenAPI-first│ (Rust)      │ AI agents   │ WS / SSE     │ outbox→broker │    each = own image,
   └──────┬───────┴──────┬──────┴──────┬──────┴──────┬───────┴───────┬───────┘    own Deployment/HPA,
          └──────────────┴── Connect/gRPC (protobuf contract) ──────┘              on/off per env
                              ┌──────────────┐
                              │ engine (Go)  │  ← domain logic, only thing that touches the DB
                              └──────┬───────┘
                       PostgreSQL (CloudNativePG) · broker · Keycloak · OTel → Grafana LGTM
```

1. **Split the engine from the API layer: yes.** One **engine** holds all business rules and owns Postgres. It exposes one internal contract, protobuf over **Connect RPC** (it speaks gRPC, gRPC-Web and JSON). Every public API style is a thin, stateless **adapter** that translates protocol ↔ engine calls. That gives you:
   - **Pluggability:** an adapter is a deploy-time on/off (Kustomize component / compose profile).
   - **Independent scaling** per adapter.
   - **One source of truth:** there's no logic duplication, so REST and GQL can't drift apart.
   - **gRPC as a free demo API:** the engine already speaks gRPC, so publishing it through a gateway adds a 4th API style (alongside REST, GraphQL and MCP) with zero extra code. It also lets you demo gateway gRPC features, such as gRPC↔JSON transcoding.

   The engine starts as a *modular monolith* (catalog, inventory, booking, customer, pricing modules). Split it into services only if a demo needs it. That's what keeps this simple.
2. **Data: PostgreSQL** (CloudNativePG operator in k8s). It gives transactions for "no overbooking", JSONB for localized text, pgvector later for AI search, and a transactional **outbox** table to drive events.
3. **Events (protocol-generic):** the engine writes to the outbox. The `events` adapter publishes **CloudEvents**, a vendor-neutral envelope, and they are documented with **AsyncAPI**. The adapter uses Go's **Watermill** library, which puts one interface over Kafka, NATS, RabbitMQ (AMQP/MQTT/STOMP), cloud pub/sub and SQL. Choosing a broker is therefore a config value, not a rewrite. It also gets an outbound **webhooks** sink (partners subscribe to events), which is a classic API-management demo. The default broker gets picked in phase 8, and multi-protocol = run 2 sinks at once.
4. **Languages (best fit per module):**

   | Module | Lang | Why |
   |---|---|---|
   | engine, rest, realtime, events | **Go** | memory-safe, static binary on distroless/scratch (~15 MB), sqlc + oapi-codegen, k8s-native |
   | graphql | **Rust** (async-graphql + axum, tonic client) | shows that an adapter can be in any language; a small, stateless adapter is the right size for it |
   | mcp | **TypeScript** (official MCP SDK) | the reference SDK; the spec moves fast and TS gets updates first |
   | UIs | **TypeScript** | best component ecosystem |
   | SOAP | skip | only add it if a customer demo asks; it would be another Go adapter |
5. **UI:** a headless app plus pluggable UIs, which are just more API consumers going through the gateway. **React + Vite SPA, TanStack Router/Query, shadcn/ui + Tailwind**, served as static files from a distroless/Caddy image. That means no Node server in prod, the smallest attack surface, and every call is visible to the gateway. There are two apps:
   - `web`: a public booking site with professional UX.
   - `ops`: the employee back-office.
6. **"API inspector" = observability, not custom UI.** All modules use OpenTelemetry with W3C trace propagation from gateway → adapter → engine → DB/broker. Traces, logs and metrics go to the **Grafana LGTM** stack (`grafana/otel-lgtm` for local use). The UI gets a small dev drawer that shows the trace ID with a link into Grafana. **Ready-made dashboards ship as code** (JSON provisioned via ConfigMaps):
   - per-API-layer RED (rate/errors/duration) side by side
   - a business funnel (searches → holds → bookings, revenue)
   - per-partner usage
   - an event-flow dashboard
   - an AI usage dashboard (tokens, tool calls, cost) in phase 9
   - SLO burn alerts

   k6 runs also export their results into Grafana.
7. **IdP: yes, Keycloak.** Every gateway vendor documents integration with it, which matters for vendor-neutral demos. It covers:
   - OIDC + PKCE for the UIs.
   - client-credentials for partners and agents.
   - roles for ops staff.

   Adapters validate JWTs behind a flag (`BOLDLY_<ADAPTER>_AUTH_MODE=app|gateway|off`), so the "before/after" demo is literally moving auth from the app into the gateway.

   **Internal (east-west) security story (late phase 12 only; early phases stay plain and simple).** The app code stays plain gRPC, and security layers are added as Kustomize components you toggle per demo:
   - *Before:* anything in the cluster can call the engine directly and bypass the gateway. You can demo that hole.
   - *Step 1:* a `netpol` component (NetworkPolicy) lets only the adapters reach the engine. It's free and works on every gateway.
   - *Step 2:* a `mesh` component (**Istio ambient**: free, sidecar-less, Gateway API based) adds mTLS and per-service authz between adapters and the engine. Use it when the gateway being demoed has a mesh story; otherwise leave it out.
   - *Step 3:* adapters forward the end user's JWT to the engine, and the engine can check claims behind a flag. That's the "zero trust: identity all the way down" story.
8. **Demo hooks built in:** fault/latency injection toggles in the engine (so retries, caching and circuit breakers visibly do something), a k6 load generator, and seeded partners and plans.
9. **Delivery:**
   - **Monorepo.**
   - GitHub Actions with path filters build each module separately.
   - Multi-arch images go to GHCR, signed with **cosign** (keyless), with **SBOM + Trivy** checks.
   - **Argo CD** (free, its UI demos well) runs app-of-apps on **kind**, with Kustomize base + components + overlays (`local`, `cloud`).
   - Helm is only for third-party pieces (CNPG, Keycloak, broker, LGTM).
   - **docker compose with profiles** is the fallback.

### Demo reset (resettable for each customer)
- **Data:** seeds are code. They are deterministic (fixed IDs), **dates are relative to "today"** (voyages always lie in the future), and they come as **scenario packs** (`baseline`, `peak-season`, `disruption`). `task demo:reset [pack]` wipes the schema, re-migrates and re-seeds.
- **Other state:**
  - The broker gets its topics/queues purged.
  - Keycloak gets its realm re-imported from git (partners and test users included).
  - Grafana dashboards are code, and telemetry can optionally be wiped.
- **Config:** demo-time changes go on a throwaway branch `demo/<customer>` that Argo CD tracks. Reset means pointing Argo back to `main`, which rolls back any toggled component (mesh, netpol, adapters).
- **k8s:** reset runs as a Job (also an Argo CD sync hook). In compose it's the same task. The ops UI gets an admin-only "Reset demo" button.
- **Out of scope:** gateway-vendor config. Each vendor demo kit brings its own reset script (phase 11).

### Story & name
Build an original universe that is unmistakably Star Trek-flavoured. A "™ Paramount" note doesn't grant a licence, and gateway demos are commercial use, so actual Star Trek names, ships, species and logos are out.
- **Allowed:** generic sci-fi tropes nobody owns (starships, FTL, stations, alien species, first-contact sites, nebula tours) plus homage that nerds will catch:
  - a registry-number style for starships (`BSV-1701`, never `NCC-`)
  - punny seed data
  - error messages like "hailing frequencies closed" for 503s
  - itinerary jokes
- **Decision: play it safe.** Original names only, in public and private demos. The homage has to be obvious enough that nerds instantly recognise the inspiration, without using any name, logo or quote. There is no Star Trek seed pack.

The domain:
- **Voyages** on **starships** with cabin classes and capacity per class. Canonical terms live in [glossary.md](glossary.md).
- **Itineraries** of port calls at planets and stations.
- **Shore excursions** as bookable add-ons with their own capacity.
- **Dynamic pricing** and multi-currency (credits ↔ EUR/USD).
- **Loyalty tiers**.
- **Traveller profiles** with species needs (gravity, atmosphere), which give the AI concierge real constraints to reason about.
- **Fake travel documents**, which are good for PII-masking demos.
- **Partner agencies** (B2B with plans and quotas).
- A **mock payment provider** (an outbound API).
- **Disruption events** ("ion storm delays voyage") that drive the event and realtime demos.

All four consumer types are in scope, phased in below.
**Name: Boldly** ("Boldly — expeditions to the frontier"). Repo `boldly`, modules `boldly-engine`, `boldly-rest`, `boldly-graphql`, `boldly-mcp`, … Shore excursions are called **treks** in the product (e.g. "Nebula Rim Trek"), which is a common word used as a noun, never paired with Star/Space. Trademark check: see [ADR 0002](adr/0002-name-boldly.md).

---

## Roadmap (each phase ends demoable)

Done so far: phases 0, 1 and 2.

| # | Phase | Outcome |
|---|---|---|
| 0 | Foundations | new repo, name, domain glossary, monorepo layout, `mise` tool pins, Taskfile, ADRs |
| 1 | Walking skeleton | Postgres schema + seed, Go engine (catalog read), logging foundation (ADR, `slog` JSON, access logs, `trace_id`), REST adapter, compose, CI → GHCR |
| 2 | Booking core + reset | cabin classes, treks, fares (CRD/EUR/USD), customers and travellers (names only); holds → confirm → cancel, no overbooking, idempotency keys, outbox table, audit records (same transaction as the change), REST calls for all of it; scenario packs `baseline` and `peak-season`, `task demo:reset` |
| 3 | Public UI v1 | content model first (ADR: descriptions, pictures, species, languages; then the content itself), `web` booking flow via REST |
| 4 | k8s + GitOps | kind, CNPG, Kustomize components, Argo CD app-of-apps, reset Job + `demo/<customer>` branch flow, cosign/SBOM/Trivy, distroless |
| 5 | Observability | OTel in all modules, LGTM, logs shipped to Loki and linked to traces, inspector drawer, dashboards |
| 6 | Identity | Keycloak realm-as-code, UI login, partner client-creds, `BOLDLY_<ADAPTER>_AUTH_MODE`; first demo scenario: moving the login check to a gateway (ADR 0016) |
| 7 | GraphQL adapter | Rust adapter over Connect/gRPC |
| 8 | Events + realtime | broker decision, CloudEvents, AsyncAPI, WS/SSE live availability & disruptions, `disruption` scenario pack |
| 9 | MCP + AI concierge | TS MCP server (search/hold/book tools), pgvector destination guides |
| 10 | Ops UI | back-office: inventory, disruptions, partners (ops API); demo reset button (admin API) |
| 11 | Demo kit | fault injection, k6, before/after scripts per gateway, docs |
| 12 | East-west security | `netpol` component, JWT forwarding to engine, optional Istio ambient `mesh` component |

Phases 7–11 can be done in any order or skipped. Each adapter is independent.

## Verification (per phase)
- Unit + integration tests (testcontainers Postgres) in CI.
- A `task up` (compose) smoke test: hitting REST/GQL/MCP returns seeded voyages.
- From phase 4: Argo CD shows Synced/Healthy on kind, and an e2e job runs on kind in GitHub Actions.
- From phase 5: a trace spans gateway → adapter → engine → Postgres in Grafana.

## Open decision points (deferred, not blocking)
- Default broker behind Watermill: phase 8.
- Where Argo CD reads manifests from: start in a `deploy/` folder in the code repo, and move to a separate config repo only if CI tag-bump commits or permissions get messy.
- Diagrams: ASCII art for now; later proper architecture diagrams (not toy drawings). Try Mermaid first (text in the page, drawn by GitHub); if it doesn't look professional enough, choose another tool.
- First releases (phase 4): the version rules are in ADR 0011 (one version per program). Open: when each program releases `0.1.0`, likely when phase 4's deploy files start naming exact versions; and how a release is made, by hand (tag, CI builds) or worked out from Conventional Commits. Each program's README then gets its own version badge.
- Kubernetes engine (phase 4): people who already run a Kubernetes (Rancher Desktop's, Docker Desktop's, a cloud one) shouldn't be told to install another. Discuss: Boldly runs on any Kubernetes, with kind only as the default for CI and for people without one?
- Where the AI concierge lives (phase 9): a chat panel in `web`, a separate agent other apps can call, or both.
- Discovery cards (phase 9): an MCP server card for the `mcp` adapter and an A2A agent card for the concierge, so other programs can find them and learn how to connect. Both standards are still changing; check their state then.
- AI gateway demos (phases 9 and 11): which ones to script, e.g. limits on AI use per caller, checking prompts for misuse, hiding personal data before it reaches a model, routing between models.
- Agent to agent (after phase 9): a partner's travel agent talks to Boldly's concierge over A2A.
- Galaxy map (after v1): a map of destinations, voyages and routes. It needs a position for every destination, so decide coordinates with the content model in phase 3, even if the map comes later.
