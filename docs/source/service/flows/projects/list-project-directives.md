# GET /v1/projects/{projectId}/directives

Paginated list of project directives, optionally filtered by `kind`. Directives are added via [add-project-directives.md](./add-project-directives.md) and removed via [remove-project-directive.md](./remove-project-directive.md).

## Entry

UI directive browser or agent context needs paginated project guidance rows.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "read")` — `CanInProject(..., "project", "read")`

Route: `routes.go` — `requirePrjPerm("project", "read")(projectsH.ListDirectives)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Headers | `Authorization`, `X-Organization-Id` |
| Query | `offset`, `limit` via `httputil.PaginationFromRequest` — defaults `offset=0`, `limit=20`, max `limit=1000`; optional `kind` → `strings.ToUpper` → `project.DirectiveKind` pointer |
| Body | none |

## Handler (`projects.Handler.ListDirectives`)

`handlers/projects/list_directives.go`:

1. `offset, limit := httputil.PaginationFromRequest(r)`
2. Build `listdirectives.Command` with org id, project id, pagination, optional `Kind`
3. `h.listDirectives.Execute(ctx, cmd)`
4. Any error → **404** with `err.Error()` (includes DB failures from list step)
5. Map items to `DirectiveDTOOut`; **200** `httputil.Chunk[DirectiveDTOOut]` `{ "offset", "limit", "total", "items" }`

## Use case (`listdirectives.UseCase.Execute`)

`usecases/projects/directives/list/use_case.go`:

1. `projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)`
   - DB error → `get project: %w` → handler **404**
   - `p == nil` → `project not found: %s` → handler **404**
2. `projects.ListDirectives(ctx, p.ID, cmd.Kind, cmd.Offset, cmd.Limit)`
   - Error → `list directives: %w` → handler **404**
3. Map domain directives to `DirectiveItem` (id, kind string, name, content); return `Total` from window query

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.ProjectRepository` | `ListDirectives` | `projectrepository/postgresql/list_directives.go` — `wsp_directives`, `count(*) OVER()`, `ORDER BY kind, name`, `LIMIT NULLIF($n, 0)` |

Bootstrap: `listdirectives.NewUseCase(projects)`.

## Effects

Read-only query on `wsp_directives`.

## Response

- **200** chunk: `items[]` with `{ "id", "kind", "name", "content" }`, plus `offset`, `limit`, `total`
- **404** any use-case error (project missing or list failure)
- **401** / **403** middleware

E2E: default `limit=20`; `limit=9999` clamps to 1000 (`directives_negative_test.go`).

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projects/list_directives.go` |
| Pagination | `internal/httputil/chunk.go` (`PaginationFromRequest`) |
| Use case | `usecases/projects/directives/list/use_case.go` |
| Repo | `adapters/repositories/projectrepository/postgresql/list_directives.go` |
