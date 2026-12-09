# Boldly

For AI coding tools working on this repository (Claude Code reads it through `CLAUDE.md`): the project's rules.

A demo platform for API-management and AI-gateway "before/after" demos. It is vendor-neutral. The fictional company, Boldly, runs expedition cruises to the frontier of space. Boldly is the successor to the archived nodetours project.

Full plan and roadmap: [docs/PLAN.md](docs/PLAN.md). Decisions and their reasons: [docs/adr/](docs/adr/).

## Key decisions (details in ADR 0001)
- A Go **engine** owns PostgreSQL and all business logic. It exposes a protobuf/Connect contract.
- Each public API style is a thin, stateless **adapter** with its own image. Adapters can be turned on/off and scaled independently:
  - REST (Go, OpenAPI-first)
  - GraphQL (Rust)
  - MCP (TypeScript)
  - realtime WS/SSE (Go)
  - events (Go, Watermill + CloudEvents/AsyncAPI)
- UIs are React + Vite SPAs (TanStack, shadcn/ui) served as static files. They are API consumers like any other: `web` (public) and `ops` (back-office).
- Keycloak is the IdP. Adapters use `BOLDLY_<ADAPTER>_AUTH_MODE=app|gateway|off`.
- Observability: OpenTelemetry sent to Grafana LGTM, with dashboards as code.
- Delivery:
  - monorepo
  - GitHub Actions → GHCR, with cosign, SBOM and Trivy
  - Argo CD on kind with Kustomize
  - docker compose profiles as the fallback
- Demos must be **resettable**: deterministic seeds with dates relative to today, plus `task demo:reset`.
- Keep early phases simple. East-west security (netpol, mesh) waits until phase 12.

## Story rules
- An original universe that is unmistakably Star Trek-inspired, but uses **no** Star Trek names, ships, species, logos or quotes. This applies in both public and private demos.
- How close we get: Trek *conventions* are fine (registry codes, "Prime", Roman-numeral planets, ion storms, stardate-style times). Ordinary words are fine unless the combination recreates a Trek element (e.g. *Enterprise* + `1701`). A registry number on its own is fine, also one Trek used, as long as the name with it is a different ship's. Never use words Trek invented (species, technology, Starfleet). Species may share archetypes (stoic logicians, honour-bound warriors), never a Trek species' whole package. Test: would anyone's legal team even ask?
- Shore excursions are called "treks", as a common noun. Never pair "trek" with Star/Space.

## Working agreement
- Comments are written for a reader new to Go: say what each piece does and why; explain a Go construct (defer, channels, select, `%w`, generics, compile-time checks, …) once per file where it first appears. If comments start to repeat what the code plainly says, flag over-commenting.
- Code follows each language's official conventions (Go: Effective Go, Code Review Comments, package docs); every commit gets a short convention check, and after fixing a rule the whole code is searched for it again.
- Each significant decision gets an ADR in `docs/adr/NNNN-title.md` with Context / Decision / Consequences. ADRs record the rule and why, not before/after lists (those go in the commit message).

## Conventions
- File names (ADR 0004): tool/language convention first (`Taskfile.yaml`, Go/Rust `snake_case`, TS `kebab-case`), otherwise lowercase `kebab-case`. YAML is always `.yaml`.
- Code and test organization (ADR 0006): one idea per file, every file starts with a comment saying what it holds, tests in `foo_test.go` next to `foo.go`, case names say "situation gives result". Tests run only via `task test` / `task test-quick`.
- Documentation (ADR 0010): the README only points; pages in `docs/` are `start/`, `guides/`, `concepts/` or `reference/`; each program has a `README.md` in its folder; one fact on one page; every page starts with who it is for.
- Domain terms come from [docs/glossary.md](docs/glossary.md). Use them unchanged in code, APIs and UI.
- Follow-ups are GitHub issues: label `shortcut` (a deliberate simplification to revisit), `upstream` (waiting for another project) or `bug`, with the phase as milestone. A `shortcut:` comment in code names its issue, e.g. `(#9)`, and the issue names the file.
- Commits follow Conventional Commits: `type(scope): description`. Types: `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `ci`. Scope is the area (`proto`, `deploy`, `engine`, `rest`, …).
- Local settings have working defaults in the files; personal overrides (e.g. `BOLDLY_POSTGRES_PORT`) go in the gitignored `mise.local.toml` under `[env]`.
- Settings (ADR 0008): programs read only environment variables, named `BOLDLY_<PART>_<SETTING>` (e.g. `BOLDLY_ENGINE_PORT`), all in one place at start-up. Every new one gets a row in `docs/reference/configuration.md` in the same commit.
