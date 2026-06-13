# DELETE /v1/projects/{projectId}

Deletes a project scoped to the current organization. Success yields an empty body (204). Created via [create-project.md](./create-project.md).

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "delete")` — `CanInProject(..., "project", "delete")`

Route: `routes.go` — `requirePrjPerm("project", "delete")(projectsH.DeleteProject)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`projects.Handler.DeleteProject`)

`delete_project.go`:

1. `projectID := r.PathValue("projectId")`
2. `h.deleteProject.Execute(ctx, deleteproject.Command{ OrganizationID, ProjectID })`
3. Error → **404**
4. Success → `w.WriteHeader(204)` (no JSON body)

## Use case (`deleteproject.UseCase.Execute`)

`usecases/projects/resources/projects/delete/delete_project_execute.go`:

1. `h.projects.Delete(ctx, cmd.OrganizationID, cmd.ProjectID)` — single repository call
2. Return empty `Response`

Cascade deletes (trackers, members, etc.) depend on DB/repo implementation in `projectrepository/postgresql`, not on extra use-case steps.

## Adapters

- `output.ProjectRepository.Delete`

## Effects

Removes project row (and DB-level dependents per migration/FK rules in postgres adapter).

## Response

- **204** No Content
- **404** delete/get failure surfaced as not found
- **403** / **401** from middleware

## Code index

| Layer | Path |
|-------|------|
| Handler | `handlers/projects/delete_project.go` |
| Use case | `usecases/projects/resources/projects/delete/delete_project_usecase.go` |
| Repo | `adapters/repositories/projectrepository/postgresql/` |
