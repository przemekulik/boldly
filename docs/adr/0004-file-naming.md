# 0004: File naming conventions

- Status: accepted
- Date: 2026-11-18

## Context
A polyglot monorepo collects files from many tools, each with its own habits (`.yml` vs `.yaml`, `Taskfile` vs `taskfile`).
Without a rule, the repo ends up with a mix, and people guess.

## Decision
1. **A tool's or language's convention wins** where one exists:
   `Taskfile.yaml`, `Dockerfile`, `README.md`, `LICENSE`, `AGENTS.md`, `CLAUDE.md`, `go.mod`, `Cargo.toml`,
   `package.json`.
   - Go and Rust source files: `snake_case` (`booking_test.go`, `hold_service.rs`).
   - TypeScript/React source files: `kebab-case` (`voyage-card.tsx`), matching shadcn/ui and TanStack Router.
2. **Otherwise: lowercase `kebab-case`** for files and folders (e.g. `docs/adr/0004-file-naming.md`).
3. **YAML files always use `.yaml`**, never `.yml`. It's the extension the YAML spec recommends,
   and every tool we use accepts it (Task, GitHub Actions, Docker Compose `compose.yaml`, Kustomize, Buf, Argo CD).

## Consequences
- One answer to "what do I call this file?" without looking around.
- Some tools' docs show `.yml` examples (Task, GitHub Actions); we rename on copy.
