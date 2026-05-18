# GET /v1/templates

Lists the latest published, non-deprecated template package per `package_id` from the marketplace catalog. Get a specific package via [get-template-package.md](./get-template-package.md); browse all versions of a package via [list-template-versions.md](./list-template-versions.md).

## Entry

Repository creation UI or agent needs paginated template choices before calling project-scoped initialize/create flows.

## HTTP chain

`middleware.Recovery()` → `authMw` — no `orgMw`, no RBAC. Registered when `repositoriesH != nil`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization` (Bearer) |
| Query | `offset`, `limit` via `httputil.PaginationFromRequest` (defaults `0` / `20`, max `1000`) |
| Body | none |

## Handler (`repositories.Handler.ListTemplates`)

`handlers/repositories/handler.go`:

1. Parse pagination
2. `h.templates.ListLatest(r.Context(), nil, offset, limit)` — `stacksFilter` is always `nil` (no stack filter on this endpoint)
3. DB error → **500**
4. Map each `template.Template` via `mapTemplateToResponse`; **200** `{ "templates": [...], "total": int }`

No application use case — handler calls `output.TemplateRepository` directly.

## Adapters

| Port | Method | SQL behavior |
|------|--------|----------------|
| `output.TemplateRepository` | `ListLatest` | `templaterepository/postgresql/templates.go` — per `package_id`, row with highest `version` where `published_at IS NOT NULL` and `deprecated_at IS NULL`; page ordered by `t.created_at DESC`; separate count query |

Table: `vcs_templates`.

## Effects

Read-only.

## Response

- **200** — each template: `id`, `package_id`, `version`, `name`, `description`, `naokifile`, optional `published_at` / `deprecated_at` (RFC3339); plus `total`
- **401** missing/invalid bearer
- **500** count or list query failure

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/repositories/handler.go` (`ListTemplates`) |
| Port | `core/ports/output/templaterepository.go` |
| Adapter | `adapters/repositories/templaterepository/postgresql/templates.go` |
