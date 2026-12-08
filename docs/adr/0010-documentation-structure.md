# 0010: Documentation structure

- Status: accepted
- Date: 2026-12-08

## Context
Words used here, each with one meaning: a **page** is one Markdown file (in `docs/`, or a `README.md`); a **program**
is the engine, an adapter or a UI; a **reader** is a person who reads a page.

Boldly's pages will have four kinds of reader, each with a different question:

| Reader | Question |
|---|---|
| presenter | How do I run a demo, and reset it afterwards? |
| developer | How do I set up my machine, and test and change a program? |
| API user | What does an API (REST, GraphQL, MCP, …) offer? |
| anyone curious | What is Boldly, and how does it work? |

Until now the README answered all four questions at once, so every reader had to read past the other readers'
answers. It will only get worse: every new program and every demo adds more.

## Decision

### 1. Four kinds of page
Every page in `docs/` does exactly one of four things, and its folder says which. The split follows
[Diátaxis](https://diataxis.fr), a widely used method for technical documentation.

| Folder | The page helps the reader … | Example |
|---|---|---|
| `docs/start/` | learn, step by step | set up a machine |
| `docs/guides/` | do one task | run the tests, regenerate code |
| `docs/concepts/` | understand | how a request travels through the programs |
| `docs/reference/` | look something up | every setting, every task |

Two more folders: `docs/demos/` has one page per demo (set up, "before", "after", reset), and `docs/adr/` has the
decisions. `docs/PLAN.md` and `docs/glossary.md` stay where they are.

A folder is created only when its first page is written: no empty folders.

### 2. The README only points
The repository's `README.md` holds: what Boldly is (a few sentences), one drawing of the programs, the quick start
(the fewest commands that give a running system), and links to the other pages. Nothing else.

### 3. One page per program
Each program has a `README.md` in its folder (e.g. `engine/README.md`): what the program does, its contract, and how
to run and test only this program. GitHub shows it when a reader opens the folder.

### 4. One fact, one page
Every fact is written on exactly one page; other pages link to it and never copy it. For example, the settings are
only in `docs/reference/configuration.md` (ADR 0008).

### 5. Every page says who it is for
Each page starts with one sentence: who it is for and what it answers. `docs/README.md` lists every page in `docs/`,
one line each.

## Consequences
- Every reader finds their answer without reading other readers' answers.
- A new fact first needs a decision about which page it belongs on; rule 4 makes that decision explicit.
- The README stays short however large Boldly gets.
- Pages link to each other a lot, so a moved page means updating its links.
