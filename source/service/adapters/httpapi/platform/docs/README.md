# Platform API

HTTP API for authentication, projects, trackers, tickets, and related resources.

**Human-readable documentation** (integration tests, route coverage) lives under **[`docs/source/service/presentation/service/`](../../../../../../docs/source/service/presentation/service/README.md)** in the repository root — not only this folder.

| In-repo artifact | Purpose |
|------------------|---------|
| [`routes.go`](../routes.go) | **Source of truth** for registered method + path |
| [`openapi.yaml`](./openapi.yaml) | OpenAPI 3.1 schema (colocated with handlers) |
| [`source/service/presentation/service/e2e/`](../../../../presentation/service/e2e/README.md) | Integration tests (`//go:build integration`) |

## Conventions

- Org-scoped routes require `X-Organization-Id` (see `routes.go` and middleware).
- Protected routes require `Authorization: Bearer <access-token>` (except public auth endpoints).
- Request bodies are `application/json`; max body size **1 MiB** (see `httputil`).
- Unknown JSON fields are rejected (**400**).
- Errors use `{ "error": "message" }`.

## Full specification

See [`openapi.yaml`](./openapi.yaml). A historical copy also exists at `legacy/src/presentation/api/docs/openapi.yaml`; prefer this tree’s `openapi.yaml` when working on `source/service`.
