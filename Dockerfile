# syntax=docker/dockerfile:1.7
#
# Builds the naoki-agents API binary (source/service/presentation/service).
# The service tree is ~75 separate Go modules stitched together with local
# `replace` directives (see presentation/service/go.mod) rather than a single
# root module or a committed go.work — so the build context must contain the
# whole source/service tree **and** source/services (ecosystem slice replaces),
# and `go build` resolves everything from disk.
#
# Build (from repo root) — prefer the MetaSignature wrapper:
#   go run -C scripts/service/build-docker . -t naoki-api:local
# That writes buildmeta/zz_meta_signature_gen.go (init sets sealed signature + status
# 200), runs docker build, then removes the gen file.
# Raw `docker build` without the gen file keeps defaults → signature 404.
#
# Run against a local `supabase start` stack — needs a *plain* KEY=value env
# file (Docker's --env-file doesn't parse the repo's SHEXPORT `export ` lines
# or the YAML variant), and `host.docker.internal` in place of 127.0.0.1
# since the container is a separate network namespace from the host where
# Supabase's ports are published:
#   docker run --rm -p 8080:8080 --env-file <plain-docker.env> naoki-api

# Exact patch: 1.25 is out of support; 1.27.3 carries the Oct-2026 crypto/x509, crypto/tls and net/http fixes.
FROM golang:1.27.3-bookworm AS builder
WORKDIR /src
COPY source/service/ ./source/service/
COPY source/services/ ./source/services/
WORKDIR /src/source/service/presentation/service

ARG TARGETOS
ARG TARGETARCH
# Cache mounts: GOCACHE is /root/.cache/go-build (HOME=/root); GOMODCACHE is /go/pkg/mod
# (GOPATH=/go in golang images). CI persists both across runs (buildkit-cache-dance).
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/naoki-api .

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
