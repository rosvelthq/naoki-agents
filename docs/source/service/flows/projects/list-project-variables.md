# GET /v1/projects/{projectId}/repositories/{repositoryId}/variables

Lists configured variables for one linked repository (`wsp_variables`). Sensitive values are omitted (metadata/`reference` only). Sibling writes: [upsert-project-variable.md](./upsert-project-variable.md), [delete-project-variable.md](./delete-project-variable.md).

## Route availability

Inside `if projectRuntimeH != nil` in `routes.go`, with `requirePrjPerm("project", "read")`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePrjPerm("project", "read")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `repositoryId` (Naoki `vcs_repositories.id`) |
| Headers | `Authorization`, `X-Organization-Id` |

## Handler

`handlers/projectruntime/variables.go` → `ListVariables`:

1. Resolve `varslist.UseCase` from request scope
2. `Execute` with `ProjectID` + `RepositoryID`
3. Map rows → `{ "variables": [{ name, value?, sensitive, reference?, value_target }] }`

## Use case

`usecases/projects/resources/variables/list`:

1. Load project; missing → `project.ErrNotFound` → **404**
2. Ensure `vcs_links` exists for `(project, repository)` — unlinked → `variable.ErrRepositoryNotLinked` → **404**
3. `ListByRepo` on the variables repository (`wsp_variables`)

## Effects

Read-only.

## Response

- **200** configured variables (plaintext only when `sensitive=false`)
- **404** project missing or repository not linked
