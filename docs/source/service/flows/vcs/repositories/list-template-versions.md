# GET /v1/templates/{packageId}/versions

Lists **all** stored versions for a template package, newest `version` first. Includes unpublished and deprecated rows (unlike [get-template-package.md](./get-template-package.md)). Full catalog at [list-templates.md](./list-templates.md).

## Entry

Version picker or audit UI needs full version history for one `package_id`.

## HTTP chain

`middleware.Recovery()` → `authMw` — no `orgMw`, no RBAC. Registered when `repositoriesH != nil`.

## Request

| Part | Detail |
|------|--------|
| Path | `packageId` |
| Headers | Bearer |
| Body | none |

## Handler (`repositories.Handler.ListTemplateVersions`)

`handlers/repositories/handler.go`:

1. `h.templates.ListVersions(ctx, packageID)`
2. Error → **500**
3. Map each row to `TemplateResponse`; **200** `{ "versions": [...] }` (empty slice when package unknown or has no rows — still **200**)

No application use case.

## Adapters

| Port | Method | SQL behavior |
|------|--------|----------------|
| `output.TemplateRepository` | `ListVersions` | `templates.go` — `SELECT ... FROM vcs_templates WHERE package_id = $1 ORDER BY version DESC` (no published/deprecated filter) |

## Effects

Read-only on `vcs_templates`.

## Response

- **200** — `{ "versions": [ TemplateResponse, ... ] }` with same field shape as list/get latest (`naokifile` included per row)
- **401** unauthenticated
- **500** query/scan failure

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/repositories/handler.go` (`ListTemplateVersions`) |
| Port | `core/ports/output/templaterepository.go` |
| Adapter | `adapters/repositories/templaterepository/postgresql/templates.go` (`ListVersions`) |
