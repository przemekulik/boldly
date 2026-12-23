# Working on the code

For developers: how to run a program while changing it, and how to check a change before committing it. Back to
[all pages](../README.md).

## Run a program from its source code
`task up` runs every program in Docker, built from your working copy: after a change, run it again to rebuild. While
working on one program, running it straight from its source code is quicker: its logs are in your terminal and
Ctrl+C stops it. Stop its container first, because both use the same address:

```sh
task engine:stop      # the engine in Docker (rest:stop for the REST adapter)
task engine:run       # the engine from source, on the same address, 127.0.0.1:8080 (keeps running)
```

A program from source and one in Docker can work together in one direction only: the REST adapter from source
(`task rest:run`) asks whichever engine is on 127.0.0.1:8080, in Docker or not. The REST adapter in Docker always asks
the engine in Docker.

## Run the tests
```sh
task test-quick       # the tests that need no Docker: seconds, use them while coding
task test             # every test; Docker must be running
```

The engine's tests start their own, throw-away PostgreSQL in Docker (with Testcontainers), so they never touch your
demo data. Tests run only through these two tasks ([ADR 0006](../adr/0006-code-and-test-organization.md)).

## Run the checks
```sh
task lint
```

It checks the contracts (`proto/`, `adapters/rest/openapi.yaml`), all Go code, the CI workflow and the shell scripts
against the rules in the settings files listed in [Repository layout](../reference/layout.md), and every commit in the
git history for secrets (keys, tokens, passwords) with gitleaks. CI runs the same command, so what passes on your
machine passes there.

Before that, if you ran `task setup:hooks` ([setup](../start/setup.md)), git already checked each commit for secrets
as you made it. A secret found in the history stays there even after the file is fixed: anyone with a copy of the repository has it.
So a real finding means the key is changed where it was issued, not only removed from the code.

## After a contract or SQL query changes: generate code again
Some Go code is **generated**: a tool writes it from a precise description (a contract or an SQL query). Never edit
generated code by hand: change the description, then run
```sh
task gen
```

| You changed | Tool | It writes |
|---|---|---|
| `proto/` (the engine's contract) | Buf | `gen/go/` |
| `engine/queries/` or `engine/migrations/` (SQL) | sqlc | `engine/internal/db/` |
| `adapters/rest/openapi.yaml` (the REST contract) | oapi-codegen | `adapters/rest/internal/api/` |

`task gen` checks each description first and stops if it breaks a rule. Commit the generated files together with
the change that caused them.

## Keep pinned versions current
Every tool, library and image is pinned to an exact version, so updates arrive as changes you can check:

| What | Who notices a newer version | What you do |
|---|---|---|
| GitHub Actions, base images in `deploy/docker/`, Go libraries | Dependabot, weekly ([`.github/dependabot.yaml`](../../.github/dependabot.yaml)) | Review its pull request; CI runs the checks on it. Merge or close it. |
| Tools in `mise.toml`, the Postgres image, Go's version in `go.mod` | Our weekly check: it opens the issue "Pinned versions are outdated" | Change the version, run `mise install`, `task lint` and `task test`, commit. |

`task deps:outdated` runs the weekly check on your machine.
