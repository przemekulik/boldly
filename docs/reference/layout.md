# Repository layout

For developers: where everything is. Back to [all pages](../README.md).

| Path | What |
|---|---|
| `engine/` | The engine ([its page](../../engine/README.md)) |
| `adapters/rest/` | The REST adapter ([its page](../../adapters/rest/README.md)) |
| `proto/` | The engine's contract, in protobuf ([ADR 0005](../adr/0005-protobuf-contract.md)) |
| `gen/go/` | Go code generated from `proto/` |
| `internal/` | Go code shared by every Go program, e.g. `telemetry/` (log lines, trace) ([ADR 0003](../adr/0003-monorepo-layout.md)) |
| `deploy/compose/` | Everything in Docker: `compose.yaml` includes one file per part (PostgreSQL, the engine, the REST adapter) |
| `deploy/docker/` | `go.Dockerfile`: the recipe for the image of any Go program, and `go.Dockerfile.dockerignore`: what it leaves out ([ADR 0011](../adr/0011-container-images.md)) |
| `docs/` | Every other page ([list](../README.md)) |
| `Taskfile.yaml` | The tasks without an area; each area's tasks are in its folder ([Tasks](tasks.md)) |
| `mise.toml` | The version of every tool, except Go's, which is in `go.mod` |
| `.github/` | CI: `workflows/ci.yaml` (checks, then images of the programs that changed), `workflows/outdated.yaml` (the weekly check for outdated pins), `scripts/` (the workflows' scripts, with their tests), `dependabot.yaml` (what Dependabot updates), `actionlint.yaml` (rules for checking the workflows), `Taskfile.yaml` (the `ci` tasks) |
| `.githooks/` | Git hooks, e.g. the secret check before each commit; turned on with `task setup:hooks` |
| `CONTRIBUTING.md` | How to contribute; GitHub links it when someone opens an issue or pull request |
| `SECURITY.md` | How to report a security problem privately; GitHub links it from the Security tab |
| `AGENTS.md` | The project's rules for AI coding tools; `CLAUDE.md` includes it for Claude Code |
| `.golangci.yaml` | Rules for checking Go code |
| `.spectral.yaml` | Rules for checking `openapi.yaml` |
| `buf.yaml`, `buf.gen.yaml` | Rules for checking `proto/`, and how Go code is generated from it |
| `sqlc.yaml` | How Go code is generated from the SQL queries |
