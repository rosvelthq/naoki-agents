# GET /v1/projects

Returns a paginated list of project summaries for the organization in `X-Organization-Id`. Each item includes id, name, and a repository link count. Projects are created via [create-project.md](./create-project.md); individual detail via [get-project.md](./get-project.md). No project-level RBAC wrapper is registered on this route—any authenticated org member who passes `orgMw` may call it.

## HTTP chain

1. `middleware.Recovery()`
2. `authMw` — Bearer token → account context
3. `orgMw` — `X-Organization-Id` + membership check
4. **No** `requirePerm` / `requirePrjPerm` on this route (`routes.go` line 106: `orgProtected.HandleFunc("GET /v1/projects", projectsH.ListProjects)`)

Prefix mount: `protected.Handle("/v1/projects", orgMw(orgProtected))`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Query | `offset` (default 0, clamped ≥0), `limit` (default 20, max 1000) via `httputil.PaginationFromRequest` (`internal/httputil/chunk.go`) |
| Body | none |

## Handler (`projects.Handler.ListProjects`)

`list_projects.go`:

1. `offset, limit := httputil.PaginationFromRequest(r)`
2. `h.listProjects.Execute(ctx, listprojects.Command{ OrganizationID: h.organizationID(r), Offset, Limit })`
3. Map `resp.Items` → `[]ProjectSummaryDTO` (`id`, `name`, `repositories`)
4. `200` `httputil.Chunk[ProjectSummaryDTO]` with `offset`, `limit`, `total`, `items`

Errors from use case → **500**.

## Use case (`listprojects.UseCase.Execute`)

`source/service/core/application/usecases/projects/resources/projects/list/list_projects_execute.go`:

1. `h.projects.List(ctx, cmd.OrganizationID, cmd.Offset, cmd.Limit)` → `([]project.Summary, total, error)`
2. Map summaries to `ProjectItem` slice
3. Return `Response{Items, Total}`

## Adapters

- `output.ProjectRepository.List` implemented by `projectrepository/postgresql`
- Wired: `lp := listprojects.NewUseCase(projects)` in bootstrap

## Effects

Read-only query against projects table (and repository count aggregation inside repo).

## Response

- **200** `{ "offset", "limit", "total", "items": [{ "id", "name", "repositories" }] }`
- **500** list failure

## Code index

| Layer | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projects/list_projects.go` |
| Pagination | `handlers/projects/../internal/httputil/chunk.go` |
| Use case | `usecases/projects/resources/projects/list/list_projects_usecase.go` |
| Repo | `adapters/repositories/projectrepository/postgresql/` |
