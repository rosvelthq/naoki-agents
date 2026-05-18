# GET /v1/templates/{packageId}

Returns the latest **published, non-deprecated** version for a template `package_id` (marketplace “current” package). Browse the full catalog via [list-templates.md](./list-templates.md); inspect version history via [list-template-versions.md](./list-template-versions.md).

## Entry

Client needs full `naokifile` YAML for one package before enqueueing repository initialization or comparing against project links.

## HTTP chain

`middleware.Recovery()` → `authMw` — no `orgMw`, no RBAC. Registered when `repositoriesH != nil`.

## Request

| Part | Detail |
|------|--------|
| Path | `packageId` → `r.PathValue("packageId")` |
| Headers | Bearer |
| Body | none |

## Handler (`repositories.Handler.GetTemplate`)

`handlers/repositories/handler.go`:

1. `h.templates.GetLatestByPackageID(ctx, packageID)`
2. DB error → **500** with `err.Error()`
3. `t == nil` → **404** `template not found`
4. Else **200** single `TemplateResponse` via `mapTemplateToResponse`

## Adapters

| Port | Method | SQL behavior |
|------|--------|----------------|
| `output.TemplateRepository` | `GetLatestByPackageID` | `templates.go` — `WHERE package_id = $1 AND published_at IS NOT NULL AND deprecated_at IS NULL ORDER BY version DESC LIMIT 1`; `sql.ErrNoRows` → `nil, nil` |

Unpublished or deprecated-only packages yield **404** at handler layer.

No use case layer.

## Effects

Read-only on `vcs_templates`.

## Response

- **200** — `id`, `package_id`, `version`, `name`, `description`, `naokifile`, optional `published_at` / `deprecated_at`
- **404** — no qualifying published version
- **500** — query error
- **401** — unauthenticated

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/repositories/handler.go` (`GetTemplate`) |
| Adapter | `adapters/repositories/templaterepository/postgresql/templates.go` (`GetLatestByPackageID`) |
