# GET /v1/projects/{projectId}

Fetches one project by id within the current organization, including all directives embedded in the response (unpaginated full directive list from the use case). Created via [create-project.md](./create-project.md); listed via [list-projects.md](./list-projects.md).

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "read")` — `enforcer.CanInProject(accountID, projectId, "project", "read")` (`middleware.RequireProjectPermission`). Missing `projectId` path param → 400. Unknown project → **404** `project not found: {id}` when enforcer returns `output.ErrProjectNotFound`.

Route: `routes.go` — `requirePrjPerm("project", "read")(projectsH.GetProject)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` via `r.PathValue("projectId")` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`projects.Handler.GetProject`)

`get_project.go`:

1. Read `projectId` from path.
2. `h.getProject.Execute(ctx, getproject.Command{ OrganizationID, ProjectID })`
3. Error → **404** with error string
4. Success → `200` `toGetProjectResponse` → `{ id, name, directives: [{ id, kind, name, content }] }`

## Use case (`getproject.UseCase.Execute`)

`usecases/projects/resources/projects/get/get_project_execute.go`:

1. `h.projects.GetByID(ctx, organizationID, projectID)` — nil project → `fmt.Errorf("project not found: %s", …)`
2. `h.projects.ListDirectives(ctx, p.ID, nil, 0, 0)` — all directives, no kind filter, no pagination window
3. Assemble `Response{ID, Name, Directives}`

## Adapters

- `ProjectRepository.GetByID`, `ProjectRepository.ListDirectives` on `projectrepository/postgresql`

## Effects

Read-only.

## Response

- **200** project + directives array
- **404** project missing or permission enforcer project-not-found
- **403** forbidden
- **401** / org header errors from upstream middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `routes.go` |
| Permission | `internal/middleware/permission.go` |
| Handler | `handlers/projects/get_project.go` |
| Use case | `usecases/projects/resources/projects/get/get_project_usecase.go` |
