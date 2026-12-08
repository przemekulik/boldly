# Boldly

**Boldly — expeditions to the frontier.** A fictional company that runs expedition cruises to the edge of known space,
built as a vendor-neutral platform for API-management and AI-gateway "before/after" demos.

A Go **engine** holds all business logic and owns PostgreSQL. Thin, stateless **adapters** (REST, GraphQL, MCP, realtime, events)
expose it in different API styles. See [docs/PLAN.md](docs/PLAN.md) for the roadmap and [docs/adr/](docs/adr/) for the decisions.

> Status: early. Phase 1 (walking skeleton) is in progress: the engine serves a stub catalog; REST, compose wiring and CI are next.

## Prerequisites
Developed and tested on **macOS (Apple silicon) with zsh**. Linux should work as is; on Windows, use WSL2.
Commands below show zsh; where your OS or shell differs, the linked tool docs cover the alternatives.

- A Docker-compatible runtime: Docker Desktop, Rancher Desktop, OrbStack, … Tests start their own Postgres in it
  (Testcontainers). With Rancher Desktop, tell Testcontainers where Docker is, in `mise.local.toml`:
  ```toml
  [env]
  DOCKER_HOST = "unix://{{env.HOME}}/.rd/docker.sock"
  TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE = "/var/run/docker.sock"
  ```
- [mise](https://mise.jdx.dev/getting-started.html), which installs every other tool at the version pinned in [mise.toml](mise.toml).
  Activate it in your shell (zsh shown; other shells: see the mise getting-started guide):
  - Terminal: add `eval "$(mise activate zsh)"` to `~/.zshrc`
  - IDEs such as VS Code also need mise's shims on `PATH`: add `eval "$(mise activate zsh --shims)"` to `~/.zprofile`
    and restart the IDE (other setups: [mise IDE integration](https://mise.jdx.dev/ide-integration.html))

## Quick start
```sh
mise install          # install the pinned tools (go, task, buf, goose, …)
task up               # start Postgres, create the schema, and load the demo data if the database is empty
task engine:run       # run the engine on :8080
```

In a second terminal:
```sh
curl -X POST localhost:8080/boldly.catalog.v1.CatalogService/ListVoyages \
  -H 'Content-Type: application/json' -d '{}'
```

Run `task` to list every task; names follow `area:action` ([ADR 0009](docs/adr/0009-task-structure.md)).
`task down` stops the stack and deletes its data. `task db:seed` replaces the data with fresh demo data (dates
count from today; `task db:seed TODAY=2026-12-01` counts from that date, e.g. to rehearse a demo).

## Configuration
Everything works with the defaults. To override a value on your machine, set it under `[env]` in a
`mise.local.toml` file (gitignored), for example `BOLDLY_POSTGRES_PORT = "55432"`.
Names follow `BOLDLY_<PART>_<SETTING>` ([ADR 0008](docs/adr/0008-configuration.md)). Settings used to have shorter
names (e.g. `POSTGRES_PORT`); an old name in your `mise.local.toml` is now ignored, so rename it.

| Variable | Used by | Default | Meaning |
|---|---|---|---|
| `BOLDLY_POSTGRES_PORT` | compose, `db:*` tasks | `5432` | Host port of the local Postgres |
| `BOLDLY_POSTGRES_PASSWORD` | compose, `db:*` tasks | `boldly` | Password of the local dev database (not a secret) |
| `BOLDLY_ENGINE_HOST` | engine | `127.0.0.1` | IP address the engine listens on: `127.0.0.1` for this computer only, `0.0.0.0` for every connection (containers) |
| `BOLDLY_ENGINE_PORT` | engine | `8080` | Port the engine listens on |
| `BOLDLY_POSTGRES_IMAGE` | compose, tests | `postgres:18.7-alpine` (in `mise.toml`) | Postgres image; declared once so compose and tests can't drift apart |
| `BOLDLY_ENGINE_LOG_LEVEL` | engine | `info` | Lowest log level written: `debug`, `info`, `warn` or `error` (ADR 0007); anything else stops the engine at start |
| `BOLDLY_ENGINE_DATABASE_URL` | engine | set by `task engine:run` from the two `BOLDLY_POSTGRES_*` values | Postgres connection string; the engine won't start without it |
| `BOLDLY_REST_HOST` | rest | `127.0.0.1` | IP address the REST adapter listens on: `127.0.0.1` for this computer only, `0.0.0.0` for every connection (containers) |
| `BOLDLY_REST_PORT` | rest | `8081` | Port the REST adapter listens on |
| `BOLDLY_REST_ENGINE_URL` | rest | `http://localhost:8080` | Where the REST adapter finds the engine; must start with `http://` or `https://` |
| `BOLDLY_REST_LOG_LEVEL` | rest | `info` | Lowest log level written: `debug`, `info`, `warn` or `error` (ADR 0007); anything else stops the adapter at start |

## Repository layout
| Path | What |
|---|---|
| `proto/` | The engine's protobuf contract ([ADR 0005](docs/adr/0005-protobuf-contract.md)) |
| `gen/go/` | Go code generated from `proto/` (`task gen`) |
| `engine/` | The engine: `cmd/` entry point, `internal/` domain code, `migrations/`, `seeds/` |
| `deploy/compose/` | Local stack |
| `docs/` | Plan, [glossary](docs/glossary.md), ADRs |
