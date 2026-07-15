# PUT /v1/projects/{projectId}/repositories/{repositoryId}/variables/{name}

Creates or updates one `(repository, name, value_target)` row in `wsp_variables`. `sensitive=true` encrypts into `reference`/`ciphertext`/`key_id` (plaintext never returned). Sibling: [list-project-variables.md](./list-project-variables.md), [delete-project-variable.md](./delete-project-variable.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePrjPerm("project", "update")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `repositoryId`, `name` |
| Body | `{ "value", "value_target", "sensitive"? }` — `value_target` ∈ `development` \| `preview` \| `production` |

## Handler

`handlers/projectruntime/variables.go` → `UpsertVariable`:

1. Decode body; resolve `varsupsert.UseCase`
2. `ErrSensitiveOneWay` → **409** (cannot clear sensitive without delete + re-add)
3. Unlinked repo / missing project → **404**

## Use case

`usecases/projects/resources/variables/upsert`:

1. Validate name + non-empty value + `ParseValueTarget`
2. Project exists; repository linked via `vcs_links`
3. Upsert store row for the target slot

## Response

- **200** variable DTO (sensitive value omitted)
- **400** validation
- **404** project / unlinked repository
- **409** sensitive one-way
