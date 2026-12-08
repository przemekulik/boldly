# Tasks

For developers and presenters: every `task` command and what it does. Back to [all pages](../README.md).

Run `task` to print this list from the Taskfiles themselves. Names follow `area:action`, e.g. `rest:run`
([ADR 0009](../adr/0009-task-structure.md)). The tasks without an area are in the top `Taskfile.yaml`; each area's
tasks are in a `Taskfile.yaml` in its folder.

## Every day
| Task | What it does |
|---|---|
| `task up` | Start PostgreSQL, create the tables, and load the demo data if the database is empty. Safe to run again. |
| `task down` | Stop PostgreSQL and **delete its data**. |
| `task test` | Run every test. Docker must be running. |
| `task test-quick` | Run only the tests that need no Docker. |
| `task lint` | Check every contract and all Go code. CI will run the same. |
| `task gen` | Generate code again after a contract or SQL query changed. |

## Demo data (`db`)
| Task | What it does |
|---|---|
| `task db:seed` | Replace the data with fresh demo data, dates counted from today. `task db:seed TODAY=2026-12-01` counts from that day instead, e.g. to rehearse a demo. |
| `task db:migrate` | Create or update the tables (`task up` does this for you). |
| `task db:status` | Show which table changes (migrations) are applied. |
| `task db:gen` | Generate the Go code for the SQL queries. |

## Per program and area
| Area | Tasks | Its Taskfile |
|---|---|---|
| `engine` | `run`, `test`, `test-quick`, `lint` | `engine/Taskfile.yaml` |
| `rest` | `run`, `test`, `lint`, `gen` | `adapters/rest/Taskfile.yaml` |
| `proto` | `lint`, `gen` | `proto/Taskfile.yaml` |
| `shared` | `test`, `lint` | `internal/Taskfile.yaml` |
| `stack` | `up`, `down` | `deploy/compose/Taskfile.yaml` |
| `setup` | `tools` (same as `mise install`) | `Taskfile.yaml` |
