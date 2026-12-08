# Repository layout

For developers: where everything is. Back to [all pages](../README.md).

| Path | What |
|---|---|
| `engine/` | The engine ([its page](../../engine/README.md)) |
| `adapters/rest/` | The REST adapter ([its page](../../adapters/rest/README.md)) |
| `proto/` | The engine's contract, in protobuf ([ADR 0005](../adr/0005-protobuf-contract.md)) |
| `gen/go/` | Go code generated from `proto/` |
| `internal/` | Go code shared by every Go program, e.g. `telemetry/` (log lines, trace) ([ADR 0003](../adr/0003-monorepo-layout.md)) |
| `deploy/compose/` | The local stack: PostgreSQL in Docker |
| `deploy/docker/` | `go.Dockerfile`: the recipe for the image of any Go program, and `go.Dockerfile.dockerignore`: what it leaves out ([ADR 0011](../adr/0011-container-images.md)) |
| `docs/` | Every other page ([list](../README.md)) |
| `Taskfile.yaml` | The tasks without an area; each area's tasks are in its folder ([Tasks](tasks.md)) |
| `mise.toml` | The version of every tool |
| `.golangci.yaml` | Rules for checking Go code |
| `.spectral.yaml` | Rules for checking `openapi.yaml` |
| `buf.yaml`, `buf.gen.yaml` | Rules for checking `proto/`, and how Go code is generated from it |
| `sqlc.yaml` | How Go code is generated from the SQL queries |
