# Configuration

For developers and presenters: every setting Boldly defines, with its default and meaning. Back to
[all pages](../README.md).

This is the only list: every new setting gets a row here in the same commit. Names follow `BOLDLY_<PART>_<SETTING>`
([ADR 0008](../adr/0008-configuration.md)).

Everything works with the defaults. To override a value on your machine, set it under `[env]` in a
`mise.local.toml` file (gitignored), for example `BOLDLY_POSTGRES_PORT = "55432"`. Settings used to have shorter
names (e.g. `POSTGRES_PORT`); an old name in your `mise.local.toml` is now ignored, so rename it.

| Variable | Used by | Default | Meaning |
|---|---|---|---|
| `BOLDLY_POSTGRES_PORT` | compose, `db:*` tasks | `5432` | Host port of the local Postgres |
| `BOLDLY_POSTGRES_PASSWORD` | compose, `db:*` tasks | `boldly` | Password of the local dev database's owner, `boldly`, which runs migrations and resets (not a secret) |
| `BOLDLY_POSTGRES_ENGINE_PASSWORD` | compose, `db:migrate`, `engine:run` | `boldly_engine` | Password of the engine's own database user, `boldly_engine`, which may only do what the migrations grant (not a secret) |
| `BOLDLY_POSTGRES_IMAGE` | compose, tests | `postgres:19.0-alpine` (in `mise.toml`) | Postgres image; declared once so compose and tests can't drift apart |
| `BOLDLY_ENGINE_HOST` | engine | `127.0.0.1` | IP address the engine listens on: `127.0.0.1` for this computer only, `0.0.0.0` for every connection (containers) |
| `BOLDLY_ENGINE_PORT` | engine, compose | `8080` | Port the engine listens on; in compose, the engine container's port on this computer (inside Docker it is always 8080) |
| `BOLDLY_ENGINE_LOG_LEVEL` | engine | `info` | Lowest log level written: `debug`, `info`, `warn` or `error` ([ADR 0007](../adr/0007-logging-and-audit.md)); anything else stops the engine at start |
| `BOLDLY_ENGINE_HOLD_TTL` | engine, compose | `15m` | How long a new hold lasts before it expires ([ADR 0012](../adr/0012-booking-core.md)), as a Go duration: `15m`, `90s`, `1h30m`; short values let a demo show a hold expiring. Zero, negative or anything else stops the engine at start |
| `BOLDLY_ENGINE_DATABASE_URL` | engine | set by `task engine:run` and compose, as the user `boldly_engine`, from `BOLDLY_POSTGRES_PORT` and `BOLDLY_POSTGRES_ENGINE_PASSWORD` | Postgres connection string; the engine won't start without it |
| `BOLDLY_REST_HOST` | rest | `127.0.0.1` | IP address the REST adapter listens on: `127.0.0.1` for this computer only, `0.0.0.0` for every connection (containers) |
| `BOLDLY_REST_PORT` | rest, compose | `8081` | Port the REST adapter listens on; in compose, the adapter container's port on this computer (inside Docker it is always 8081) |
| `BOLDLY_REST_ENGINE_URL` | rest | `http://localhost:8080` | Where the REST adapter finds the engine; must start with `http://` or `https://` |
| `BOLDLY_REST_LOG_LEVEL` | rest | `info` | Lowest log level written: `debug`, `info`, `warn` or `error` ([ADR 0007](../adr/0007-logging-and-audit.md)); anything else stops the adapter at start |
