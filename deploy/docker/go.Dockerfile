# go.Dockerfile: the recipe for the image of any Boldly Go program (the engine, the Go adapters), ADR 0011.
# Build it from the repo root, say which program, and for which platforms, e.g.
#   docker buildx build -f deploy/docker/go.Dockerfile --build-arg PROGRAM=./engine/cmd/engine \
#     --platform linux/arm64,linux/amd64 .
# Add --target debug for the debug variant (a shell inside, for looking around in a container); CI never builds it.
#
# Each base image below is written on its FROM line as a tag (for people to read) plus a fingerprint (@sha256:…),
# which pins exactly one image: a tag can be moved by its publisher, a fingerprint can't. They are written out in
# full, not in ARG settings, because Dependabot only reads FROM lines (#12); it proposes new fingerprints (ADR 0011).

# --- Stage "build": Go and the source code. It produces one program file; nothing else from here is kept. ---
# --platform=$BUILDPLATFORM: this stage runs on the build machine's own processor type, and Go builds the program
# for the target type itself (GOOS, GOARCH below). That's fast; emulating the other type would be slow.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
ARG PROGRAM
# Set by Docker for each platform being built, e.g. linux and arm64.
ARG TARGETOS TARGETARCH
RUN test -n "$PROGRAM" || (echo "set PROGRAM, e.g. --build-arg PROGRAM=./engine/cmd/engine" && exit 1)
WORKDIR /src

# The dependencies first, as their own layer: Docker keeps each step's result (a layer) and reuses it while that
# step's inputs are unchanged, so dependencies are downloaded again only when go.mod or go.sum change.
COPY go.mod go.sum ./

# Go's version comes from go.mod (its "go 1.x.y" line), the one place it is written; the Go in the image above only
# starts the build. GOTOOLCHAIN tells Go to use exactly that version: Go downloads it and checks it against Go's
# checksum database. go env -w keeps the setting for the steps below; go version shows which Go builds the program.
# The image sets GOTOOLCHAIN=local as an environment variable, which would win over go env -w, so it is cleared first.
ENV GOTOOLCHAIN=
RUN go env -w GOTOOLCHAIN="go$(sed -n 's/^go //p' go.mod)" && go version
RUN go mod download

COPY . .
# CGO_ENABLED=0: the program needs no C libraries, so it runs on an image without them.
# -trimpath: no paths from the build machine inside the program. -s -w: leave out debug data, for a smaller file.
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -ldflags="-s -w" -o /out/program "$PROGRAM"

# --- Stage "debug": the image below plus a shell and a few tools, for looking inside a container locally. ---
# Not built unless asked for (--target debug).
FROM gcr.io/distroless/static-debian13:debug-nonroot@sha256:3e7f48d714a3298b4df1a69fbc8809dd6fadd16c306838862fffc2895b168158 AS debug
COPY --from=build /out/program /program
ENTRYPOINT ["/program"]

# --- Stage "run": the image itself. Only the program file, on a minimal base, as a non-root user. ---
# Last in the file, so it is what a build produces when no --target is given.
# distroless static: certificates, time zones and a user, nothing else (no shell). The nonroot variant runs the
# program as that user, so a break-in gets no admin rights in the container.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS run
COPY --from=build /out/program /program
ENTRYPOINT ["/program"]
