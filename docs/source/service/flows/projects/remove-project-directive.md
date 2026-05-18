# DELETE /v1/projects/{projectId}/directives/{directiveId}

Removes a single NAOKI directive from a project by row id. List directives first via [list-project-directives.md](./list-project-directives.md); the add counterpart is [add-project-directives.md](./add-project-directives.md).

## Entry

Workbench or API client drops a directive that is no longer part of project guidance.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "update")` — `CanInProject(..., "project", "update")`

Route: `routes.go` — `requirePrjPerm("project", "update")(projectsH.RemoveDirective)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `directiveId` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`projects.Handler.RemoveDirective`)

`handlers/projects/remove_directives.go`:

1. Path values → `removedirectives.Command{ OrganizationID: h.organizationID(r), ProjectID, DirectiveID }`
2. `h.removeDirectives.Execute(ctx, cmd)`
3. Any error → `httputil.WriteError(w, http.StatusBadRequest, err.Error())` — **no** `statusFor`; project-not-found and directive-not-found both surface as **400**
4. Success → `w.WriteHeader(204)`

## Use case (`removedirectives.UseCase.Execute`)

`usecases/projects/directives/remove/use_case.go`:

1. `projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)`
   - DB error → `get project: %w` → handler **400**
   - `p == nil` → `project not found: %s` → handler **400** (not `projecterrs.ErrProjectNotFound`)
2. `projects.RemoveDirective(ctx, p.ID, cmd.DirectiveID)`
   - DB/exec error → `remove directive: %w` → **400**
   - Zero rows deleted → `directive not found: %s` from postgres adapter → **400**

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.ProjectRepository` | `RemoveDirective` | `projectrepository/postgresql/remove_directives.go` — `DELETE FROM wsp_directives WHERE project_id = $1 AND id = $2`; `RowsAffected == 0` → error |

Bootstrap: `removedirectives.NewUseCase(projects)`.

## Effects

Deletes one row from `wsp_directives`.

## Response

- **204** No Content
- **400** project missing, directive missing, or repository errors (handler never maps to **404**)
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projects/remove_directives.go` |
| Use case | `usecases/projects/directives/remove/use_case.go` |
| Repo | `adapters/repositories/projectrepository/postgresql/remove_directives.go` |
