# go.Dockerfile: the recipe for the image of any Boldly Go program (the engine, the Go adapters), ADR 0011.
# Build it from the repo root, say which program, and for which platforms, e.g.
#   docker buildx build -f deploy/docker/go.Dockerfile --build-arg PROGRAM=./engine/cmd/engine \
#     --platform linux/arm64,linux/amd64 .

# The two images this recipe builds on. Change them here; the change applies to every Go program.
# Each is a tag (for people to read) plus a fingerprint (@sha256:…), which pins exactly one image: a tag can be moved
# by its publisher, a fingerprint can't. Dependabot proposes new fingerprints (ADR 0011).
# GO_VERSION: keep in step with go in mise.toml and go.mod.
ARG GO_VERSION=1.27.4
ARG GO_IMAGE=golang:${GO_VERSION}-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280
# RUN_IMAGE: a local build may override it, e.g. with the distroless debug-nonroot variant, which has a shell for
# looking inside a container. CI never overrides it.
ARG RUN_IMAGE=gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

# --- Stage 1, "build": Go and the source code. It produces one program file; nothing else from here is kept. ---
# --platform=$BUILDPLATFORM: this stage runs on the build machine's own processor type, and Go builds the program
# for the target type itself (GOOS, GOARCH below). That's fast; emulating the other type would be slow.
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
ARG PROGRAM
# Set by Docker for each platform being built, e.g. linux and arm64.
ARG TARGETOS TARGETARCH
RUN test -n "$PROGRAM" || (echo "set PROGRAM, e.g. --build-arg PROGRAM=./engine/cmd/engine" && exit 1)
WORKDIR /src

# The dependencies first, as their own layer: Docker keeps each step's result (a layer) and reuses it while that
# step's inputs are unchanged, so dependencies are downloaded again only when go.mod or go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0: the program needs no C libraries, so it runs on an image without them.
# -trimpath: no paths from the build machine inside the program. -s -w: leave out debug data, for a smaller file.
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags="-s -w" -o /out/program "$PROGRAM"

# --- Stage 2, "run": the image itself. Only the program file, on a minimal base, as a non-root user. ---
# distroless static: certificates, time zones and a user, nothing else (no shell). The nonroot variant runs the
# program as that user, so a break-in gets no admin rights in the container.
FROM ${RUN_IMAGE}
COPY --from=build /out/program /program
ENTRYPOINT ["/program"]
