# DELETE /v1/projects/{projectId}/repositories/{repositoryId}/variables/{name}

Deletes one `(repository, name, value_target)` row from `wsp_variables`. Query `value_target` is required. Sibling: [list-project-variables.md](./list-project-variables.md), [upsert-project-variable.md](./upsert-project-variable.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePrjPerm("project", "update")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `repositoryId`, `name` |
| Query | `value_target` (required) ∈ `development` \| `preview` \| `production` |

## Handler

`handlers/projectruntime/variables.go` → `DeleteVariable`:

1. Reject missing/invalid `value_target` → **400**
2. `varsdelete.UseCase.Execute` — missing row is idempotent **204**
3. Unlinked repo / missing project → **404**

## Use case

`usecases/projects/resources/variables/delete` — project + link check, then delete by `(project, repository, name, value_target)`.

## Response

- **204** deleted (or already absent)
- **400** missing/invalid `value_target`
- **404** project / unlinked repository
