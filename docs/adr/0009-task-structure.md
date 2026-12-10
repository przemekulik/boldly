# 0009: Task structure

- Status: accepted (amended 2026-12-07: rule 6, checks; 2026-12-10: rule 5 names demo:reset)
- Date: 2026-11-26

## Context
Everything a developer runs in Boldly goes through [Task](https://taskfile.dev) (`Taskfile.yaml`): starting the
stack, migrating, seeding, generating code, testing. There are ten tasks today, named without a common rule (`up`,
`db:migrate`, `engine`, `gen`, `setup`). Every new program (REST, GraphQL, MCP, the UIs) and every new service
(Keycloak, Grafana) will add more. Without a structure the list becomes hard to read, the same commands get copied
into several tasks, and nobody can guess a task's name.

Two ways of naming are common: by part of the project (`engine:test`, as in Nx or Bazel) or by stage
(`test:engine`, as in pipeline tools). We need answers to both questions: "what can I do with the engine?" and
"run every test".

## Decision

### 1. Names: `area:action`
- The **area** is a part of the project: `stack`, `db`, `proto`, `engine`, `setup`, `demo`, later `rest`,
  `graphql`, `mcp`, `web`, `ops`.
- The **action** is a verb in lower case; two words are joined by `-` (`engine:test-quick`, `db:new-migration`).

### 2. Stage tasks at the top
A few tasks without an area run one stage for **every** area: `test`, `test-quick`, `gen`, later `build` and `lint`. Besides
them, `up` and `down` stay short because they are typed most often. No other short names.

These tasks have **no commands of their own**: they only call the area tasks (rule 3), e.g. `test` calls
`engine:test`, and later also `rest:test`.

### 3. How tasks are written
- A task that needs another task **calls it by name** (`- task: db:migrate`), never copies its commands. Every
  command exists in one place only.
- Every task a person should run has a **`desc`**, the line shown by `task --list`.
- Tasks that are only building blocks for other tasks are marked **`internal: true`**, so the list shows only what a
  person should run.

### 4. Files
One `Taskfile.yaml` at the top while it stays readable (as a rule of thumb, up to about 150 lines). After that, each
area moves to its own Taskfile in its own folder (e.g. `engine/Taskfile.yaml`), included by the top one under the
area's name, so task names do not change.

### 5. What `up` does
`stack:up` starts PostgreSQL, applies the migrations (always safe: already applied ones are skipped) and adds the
demo data **only if the database is empty**. So it gives a working database, also after `down`, and it never
overwrites data someone is working with. Each program's `up` (`engine:up`, `rest:up`) first calls the `up` of what it
needs, then starts the program; `up` starts everything. Replacing the data on purpose stays a separate task
(`demo:reset`, ADR 0014).

### 6. Checks: `area:lint` and the `lint` stage
- Each area whose files can be checked has an **`area:lint`** task (`proto:lint`, `engine:lint`, `rest:lint`).
- The **`lint`** stage task runs them all. CI runs exactly `task lint`, so a check that passes locally passes in CI.
- An area's **`gen`** task calls its `lint` first, so code is never generated from a file that fails its checks.
- Editor plugins and Claude hooks give quicker feedback while editing, but they are extras: `task lint` is the check
  that counts.

Why: checks were added one tool at a time, each wired in differently (one inside a gen task, one as a hook, one
only in the editor). With one rule, every check can be run the same way, by a person or by CI.

## Consequences
- Task names can be guessed: `<part>:<verb>`. `task --list` groups each part's tasks together.
- "Run every test" is one command (`task test`), and "run every check" is another (`task lint`), for people and for
  CI, without repeating any commands.
- After `down`, one `up` is enough to work again.
- Existing tasks are renamed to follow these rules.
