# 0011: Container images

- Status: accepted
- Date: 2026-12-08

## Context
Each program runs in its own container (ADR 0001): first with docker compose, from phase 4 on Kubernetes. A
container starts from an **image**: the program packed with everything it needs to run, built from a recipe, the
**Dockerfile**. Images are stored in a registry, ours is GHCR (ADR 0001), and found there by name and **tag** (a
label on one image; one image can carry several tags).

By the end of the plan there are four Go programs (engine, REST, realtime, events), a Rust adapter (GraphQL), a
TypeScript adapter (MCP) and two web UIs. Their images are built and published by CI, run by compose and, from
phase 4, deployed by Argo CD, which deploys exactly the images our files name.

What decides the rules below: demos must be resettable to exactly the same programs; programs are turned on, off
and scaled independently (ADR 0001); everything is pinned, so the same input gives the same result; and what an
image contains decides what an attacker could use after breaking into the program.

## Decision

### 1. Names
`ghcr.io/przemekulik/boldly/<program>`, where `<program>` is the program's name as used for its folder and tasks
(`engine`, `rest`, later `graphql`, `mcp`, `web`, …). Grouping under `boldly/` shows that every image belongs to one
project.

### 2. Versions
Each program has its own version (`engine 1.2.0`, `rest 0.9.1`), following semantic versioning. A version changes
only when its program changed. The programs stay compatible through their versioned contracts (`catalog.v1`,
`/v1/…`), not through matching version numbers; which versions run together is written in the deploy files.

### 3. Tags
- Every build of a program on `main` is tagged `sha-<commit>`: from any image, the exact code can be found.
- A release of a program is also tagged with its version, e.g. `1.2.0`.
- There is no `latest` or any other tag that moves. Boldly's programs only make sense together, so nobody runs one
  on its own by hand.
- Our own files (compose now, Kubernetes from phase 4) always name an exact tag. A moving tag would change what
  `task up` or Argo CD starts without any change in git, and a demo reset could no longer restore the same programs.

### 4. Platforms
Each image holds builds for both arm64 (Apple silicon Macs, some cloud servers) and amd64 (most servers, CI), under
one name and tag; Docker picks the right one. Go builds for the other platform itself, so this costs seconds.

### 5. Recipes
- All Go programs are built the same way, so they share one recipe: `deploy/docker/go.Dockerfile`. The build
  argument `PROGRAM` says which program (the folder of its `main` package, e.g. `./engine/cmd/engine`). Copies of it
  would drift apart (the same reasoning as ADR 0009's "never copy commands").
- Programs in other languages have their own `Dockerfile` in their program folder.
- If one Go program ever needs a different recipe, it gets its own in its folder, as an exception.
- Every program's README says which recipe builds its image (ADR 0010 rule 3).
- Each recipe has its own list of files Docker leaves out, next to it and named after it
  (`go.Dockerfile.dockerignore`), because each language needs a different list.
- A Go recipe has a **build** stage (the official Go image compiles one program file) and a **run** stage (the image
  itself: only that file). Go, the source code and the build tools stay in the build stage. A **debug** stage, built
  only when asked for (`--target debug`), is the run stage plus a shell, for looking inside a container locally.
- Go's version is written once, in `go.mod`. The Go image only starts the build; Go then downloads and uses exactly
  the version in `go.mod`. mise reads the same line, so tests and images always use the same Go.

### 6. Base images
- The run stage uses **distroless `static`, `nonroot` variant**: certificates, time zones and a non-root user,
  nothing else. With no shell and no package manager, a break-in finds no tools; as a non-root user, it gets no
  admin rights in the container.
- Each base image is named once, on its stage's `FROM` line, with a tag **and a fingerprint** (`@sha256:…`). A tag
  can be moved by its publisher; a fingerprint pins one exact image. Dependabot proposes new fingerprints as pull
  requests, so security fixes arrive as tested, reviewed changes, never silently. (The images are written out on the
  `FROM` lines because Dependabot reads nothing else.)
- The debug stage uses distroless's `debug-nonroot` variant. CI and our own files never build it.

### 7. Settings come from outside
An image holds no settings of its own: they come from environment variables when the container starts (ADR 0008),
e.g. `BOLDLY_ENGINE_HOST=0.0.0.0`, so that other containers can reach the program.

## Consequences
- `task up`, Argo CD deploys and demo resets always start the same programs, and git shows every change to them.
- Images are small (about 20–25 MB) and contain almost nothing an attacker could use; nobody can open a shell in a
  running container, so the programs' JSON logs must say enough (or a local debug build is used).
- Releases are made per program, so CI needs to know which program changed (path filters, in the plan).
- Without `latest`, everyone must name an exact tag.
- Changing Go's version is one line in `go.mod`; the next image build downloads that Go once.
- Phase 4 adds signatures (cosign), a list of what each image contains (SBOM) and a vulnerability scan (Trivy).
