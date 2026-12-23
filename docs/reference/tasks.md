# Tasks

For developers and presenters: every `task` command and what it does. Back to [all pages](../README.md).

Run `task` to print this list from the Taskfiles themselves. Names follow `area:action`, e.g. `rest:run`
([ADR 0009](../adr/0009-task-structure.md)). The tasks without an area are in the top `Taskfile.yaml`; each area's
tasks are in a `Taskfile.yaml` in its folder.

## Every day
| Task | What it does |
|---|---|
| `task up` | Build and start everything in Docker: PostgreSQL with its tables and demo data (loaded only if the database is empty), the engine, the REST adapter. Safe to run again. |
| `task down` | Stop everything in Docker and **delete the data**. |
| `task test` | Run every test. Docker must be running. |
| `task test-quick` | Run only the tests that need no Docker. |
| `task lint` | Check every contract, all Go code, the CI workflow and shell scripts, and the git history for secrets. CI runs the same. |
| `task gen` | Generate code again after a contract or SQL query changed. |

## Demo data (`demo`)
| Task | What it does |
|---|---|
| `task demo:reset` | **Delete all data** and tables, build the tables again and load fresh demo data, dates counted from today. `PACK=…` picks a scenario pack: `baseline` (the default: every cabin free) or `peak-season` (nearly full ships, 136 bookings, higher prices). `TODAY=2026-12-01` counts from that day instead, e.g. to rehearse a demo. Why it rebuilds: [ADR 0014](../adr/0014-demo-reset.md). |

## Database (`db`)
| Task | What it does |
|---|---|
| `task db:migrate` | Create or update the tables (`task up` and `task stack:up` do this for you). |
| `task db:status` | Show which table changes (migrations) are applied. |
| `task db:gen` | Generate the Go code for the SQL queries. |

## Per program and area
| Area | Tasks | Its Taskfile |
|---|---|---|
| `engine` | `up`, `stop`, `run`, `test`, `test-quick`, `lint` | `engine/Taskfile.yaml` |
| `rest` | `up`, `stop`, `run`, `test`, `lint`, `gen` | `adapters/rest/Taskfile.yaml` |
| `proto` | `lint`, `gen` | `proto/Taskfile.yaml` |
| `shared` | `test`, `lint` | `internal/Taskfile.yaml` |
| `stack` | `up` (PostgreSQL with tables and demo data), `down` (same as `task down`) | `deploy/compose/Taskfile.yaml` |
| `demo` | `reset` (see above) | `demo/Taskfile.yaml` |
| `secrets` | `scan` (every commit, with gitleaks) | `Taskfile.yaml` |
| `ci` | `lint` (the workflows and shell scripts), `test` (the workflows' scripts) | `.github/Taskfile.yaml` |
| `deps` | `outdated` (the pins Dependabot can't update: tools in `mise.toml`, the Postgres image, Go's version; CI checks weekly and opens an issue) | `Taskfile.yaml` |
| `setup` | `tools` (same as `mise install`), `hooks` (the secret check before each commit; once per clone) | `Taskfile.yaml` |

A program's `up` builds it from your working copy and starts it in Docker, after what it needs: `rest:up` starts the
engine, `engine:up` starts the stack. `stop` stops only that program. `run` runs it from its source code instead
([Working on the code](../guides/develop.md#run-a-program-from-its-source-code)).
