# Working on the code

For developers: how to check a change before committing it. Back to [all pages](../README.md).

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

It checks the contracts (`proto/`, `adapters/rest/openapi.yaml`) and all Go code against the rules in the settings
files listed in [Repository layout](../reference/layout.md). CI will run the same command, so what passes on your
machine passes there.

## After a contract or SQL query changes: generate code again
Some Go code is **generated**: a tool writes it from a precise description (a contract or an SQL query). Never edit
generated code by hand: change the description, then run
```sh
task gen
```

| You changed | Tool | It writes |
|---|---|---|
| `proto/` (the engine's contract) | Buf | `gen/go/` |
| `engine/queries/` (SQL) | sqlc | `engine/internal/db/` |
| `adapters/rest/openapi.yaml` (the REST contract) | oapi-codegen | `adapters/rest/internal/api/` |

`task gen` checks each description first and stops if it breaks a rule. Commit the generated files together with
the change that caused them.
