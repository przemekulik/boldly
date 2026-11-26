# 0008: Configuration

- Status: accepted
- Date: 2026-11-25

## Context
Boldly's programs are configured with settings such as ports, the database address and the log level. Three things
made this a decision of its own:

- **Name clashes.** A setting is an environment variable, handed to a program by whoever starts it. Locally that is
  everything set on the developer's machine, so a common name like `LOG_LEVEL` or `POSTGRES_PORT`, set there for some
  other project, is silently picked up by ours.
- **Three languages, several places to run.** The programs are written in Go, Rust and TypeScript, and run locally
  (with mise), in docker compose and in Kubernetes. Each language loading config files its own way would multiply the
  ways to get it wrong.
- **Settings read all over the code.** The engine read its settings in three places, one of them half-way through
  starting up. Nobody could see in one place what it can be configured with, and a wrong value was noticed late.

## Decision

### 1. Where settings come from
Programs read **only environment variables**. They never load a config file themselves. The values come from:

| Source | What goes there |
|---|---|
| the program itself | defaults, so everything works with no settings at all |
| `mise.toml` (committed) | values that several tools share, e.g. the Postgres image used by compose and the tests |
| `mise.local.toml` (gitignored) | a developer's personal overrides |
| compose `environment:`, later Kubernetes manifests | values when running in containers, where there is no mise |

### 2. One list of settings
The **"Configuration" table in the README** lists every setting Boldly defines (read by our programs, compose file,
Taskfile or tests), with its default and meaning. It is the only list; `mise.toml` does not repeat it. Every new
setting gets a row in the same commit (already a rule in CLAUDE.md).

Settings of other software that only some machines need (e.g. for an unusual Docker setup) are not Boldly settings and
are not in the table.

### 3. Names
Every setting Boldly defines is named **`BOLDLY_<PART>_<SETTING>`**:

- `BOLDLY_` always, so that nothing else uses the same name;
- `<PART>` is the part of our stack it belongs to: one of our programs (`ENGINE`, later `REST`, `GRAPHQL`, `MCP`, …)
  or a service of our dev setup (`POSTGRES`);
- `<SETTING>` is plain words, glossary words where one fits, in upper case, joined by `_`.

A setting that several programs have gets **one name per program** (`BOLDLY_REST_AUTH_MODE`,
`BOLDLY_GRAPHQL_AUTH_MODE`), never a shared one. One rule without exceptions, and locally each program can have its
own value.

**Exception:** names that other software reads keep the name that software expects, e.g. `POSTGRES_USER` inside the
Postgres container, `GOOSE_*` for the migration tool, later `OTEL_*` (OpenTelemetry) and `KC_*` (Keycloak). We only
ever set these in our own compose file, Taskfile or manifests, for that one program.

### 4. How a program reads its settings
These rules hold for every program, whatever its language:

1. All settings are read **in one place, at start-up** (in the engine: `engine/cmd/engine/config.go`). Nothing else
   in the program reads environment variables.
2. **Defaults** live in that same place, next to the setting.
3. Every value is **checked** there: required ones present, numbers are numbers, names are known. If anything is
   wrong, the program **refuses to start**.
4. **All problems are reported together**, not only the first.
5. The program then hands each part **only the values it needs**, as it hands down the logger (ADR 0007).
6. **Secret values are never printed** (e.g. the database URL holds a password).

After the checks, the program writes **one INFO line with its settings**, secrets left out, e.g.
`"msg":"engine settings","port":"8080","log_level":"info"`, so it is clear which settings it ran with.

## Consequences
- Our settings can't clash with anyone else's, and the README shows every one of them.
- A wrong setting stops the program at once, with every problem listed.
- These names change:

  | Before | After |
  |---|---|
  | `ENGINE_PORT` | `BOLDLY_ENGINE_PORT` |
  | `DATABASE_URL` | `BOLDLY_ENGINE_DATABASE_URL` |
  | `POSTGRES_PORT` | `BOLDLY_POSTGRES_PORT` |
  | `POSTGRES_PASSWORD` (the developer's setting) | `BOLDLY_POSTGRES_PASSWORD` |
  | `POSTGRES_IMAGE` | `BOLDLY_POSTGRES_IMAGE` |
  | `LOG_LEVEL` (ADR 0007) | `BOLDLY_ENGINE_LOG_LEVEL` |
  | `AUTH_MODE` (ADR 0001, 0007, PLAN; not built yet) | `BOLDLY_<ADAPTER>_AUTH_MODE` |

  The names are updated where they appear (code, README, CLAUDE.md, the ADRs above, PLAN). An old name left in a
  developer's `mise.local.toml` stops working silently, so the README says to rename them.
- The engine gets `config.go`; `main` and `run` no longer read environment variables themselves.
