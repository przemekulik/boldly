# 0006: Code and test organization

- Status: accepted
- Date: 2026-11-19

## Context
Code and tests are read far more often than they are written, by people who are learning the codebase as well as by
the compiler. In phase 1 the first files grew by adding code wherever it was convenient: one file held several
ideas, tests for one function were spread across a file, and no file said what it contained. Readers had to scroll
and guess.

Boldly will have code in Go, Rust and TypeScript. The rules below are stated as principles first, so they apply to
every language; a table then shows how each language does it. File *names* follow ADR 0004.

## Decision

### Code
1. **A package (a folder of code) has one job, and its name says what that job is.**
   Short names are fine when readers know them (`http`, a glossary term such as `gsd`).
   Vague names such as `util`, `common` or `helpers` are not allowed.
2. **Each file holds one idea and is named after it.** The idea can be a type (`service.go` holds `Service`)
   or a feature made of several pieces (`page_token.go`). A file that needs many sections should be split.
3. **The package is described once.** In a package with several files, that description lives in its own file
   (Go: `doc.go`).
4. **Every file starts with a comment that says what it holds.** Generated files are the exception; their
   generator writes the first line.
5. **Inside a file, the most important things come first**: the main type and its main functions, then helpers.
   Sections are marked with a plain comment, `// --- Helpers ---`, never with decorative banners.
6. **The program's entry point stays thin**: it reads settings and starts things. Everything else lives in
   packages that tests can reach.

### Tests
7. **Every code file has its tests in a file with the same name**, next to it, with the language's test suffix.
8. **Setup shared by all tests in a folder lives in one file of its own**, and that file holds nothing else
   except small helpers every test file there uses.
9. **Helpers that tests in several folders need live in a shared, test-only package**, named after what it
   provides (today: `engine/internal/testdb`). They never become part of the program.
10. **Test names say what is tested; case names say the situation and the expected result**, so a failing test
    reads as a sentence: `TestGetVoyage/unknown_id_gives_not_found`.
11. **Many cases of the same behaviour go into one table**, one row per case.
12. **Every test is independent**: it never relies on another test having run first, or on data another test
    left behind. Each database test gets its own fresh copy of a test database.
13. **Failure messages say "got …, want …"**: what happened, then what should have happened.
14. **Slow tests mark themselves**, so they can be left out while coding. Tests are run only through `task`:
    `task test` runs everything; `task test-quick` runs only the tests that need no Docker.

### How each language does it

| Principle | Go | TypeScript | Rust |
|---|---|---|---|
| 3. package description | `doc.go` | `index.ts` header comment | `//!` comment in `lib.rs` / `mod.rs` |
| 7. test file next to code | `foo.go` → `foo_test.go` | `foo.ts` → `foo.test.ts` | unit tests inside `foo.rs` (`mod tests`); integration tests in `tests/foo.rs` |
| 8. shared setup | `setup_test.go` (holds `TestMain`) | the test runner's setup file | `tests/common/mod.rs` |
| 14. marking slow tests | skip when `testing.Short()` (Go's `-short` flag) | decided in phase 9 | decided in phase 7 |

## Consequences
- A reader can find any code or test by file name, and the first line of each file confirms it.
- Tests for a file are always next to it, under the same name.
- More, smaller files. Moving code between files is cheap in Go (one package is one unit), so this costs little.
- The existing engine code is reorganized to follow this ADR, without changing any behaviour; all tests passing
  before and after proves that.
- Rust and TypeScript details marked "decided in phase N" are filled in when those languages arrive.
