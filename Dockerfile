# syntax=docker/dockerfile:1.7
#
# Builds the naoki-agents API binary (source/service/presentation/service).
# The service tree is ~75 separate Go modules stitched together with local
# `replace` directives (see presentation/service/go.mod) rather than a single
# root module or a committed go.work — so the build context must contain the
# whole source/service tree, and `go build` resolves everything from disk.
#
# Build (from repo root) — prefer the imprint wrapper (git/host BUILD_* args):
#   go run -C scripts/service/build-docker . -t naoki-api:local
# Raw `docker build` still works but leaves healthz meta empty/unknown.
# Run against a local `supabase start` stack — needs a *plain* KEY=value env
# file (Docker's --env-file doesn't parse the repo's SHEXPORT `export ` lines
# or the YAML variant), and `host.docker.internal` in place of 127.0.0.1
# since the container is a separate network namespace from the host where
# Supabase's ports are published:
#   docker run --rm -p 8080:8080 --env-file <plain-docker.env> naoki-api
#
# Optional build imprint for GET /healthz?meta=signature (ldflags).
# build-docker collects these; manual example:
#   --build-arg BUILD_COMMIT=… --build-arg BUILD_BRANCH=… \
#   --build-arg BUILD_AUTHOR="$(printf '%s' 'Minor <minor@example.com>' | base64)" \
#   --build-arg BUILD_BUILT_AT=2026-09-07T12:00:00Z \
#   --build-arg BUILD_ORIGIN=GHA --build-arg BUILD_DIRTY_WORKTREE=false

FROM golang:1.25-bookworm AS builder
WORKDIR /src
COPY source/service/ ./source/service/
WORKDIR /src/source/service/presentation/service

ARG TARGETOS
ARG TARGETARCH
ARG BUILD_COMMIT=
ARG BUILD_BRANCH=
ARG BUILD_AUTHOR=
ARG BUILD_BUILT_AT=
ARG BUILD_ORIGIN=
ARG BUILD_DIRTY_WORKTREE=

RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/root/go/pkg/mod \
    META_PKG='naokiagents/service/adapters/httpapi/platform/internal/buildmeta' && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
      -ldflags="-s -w -X ${META_PKG}.CommitHead=${BUILD_COMMIT} -X ${META_PKG}.BranchHead=${BUILD_BRANCH} -X ${META_PKG}.Author=${BUILD_AUTHOR} -X ${META_PKG}.BuiltAt=${BUILD_BUILT_AT} -X ${META_PKG}.Origin=${BUILD_ORIGIN} -X ${META_PKG}.DirtyWorktree=${BUILD_DIRTY_WORKTREE}" \
      -o /out/naoki-api .

# distroless/static: no shell, no package manager, CA certs + tzdata only.
# The binary is a static Go build with no CGO deps, so this is enough —
# outbound TLS to LLM vendors / GitHub / Supabase / SES needs the CA bundle,
# nothing else in the image talks to the OS.
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
COPY --from=builder /out/naoki-api /naoki-api

# ECS/ALB health checks hit GET /healthz over HTTP directly — distroless has
# no shell or curl to run a Docker-level HEALTHCHECK, so that check lives at
# the load balancer / target group instead, not in this image.
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/naoki-api"]
