# DELETE /v1/projects/{projectId}/secrets/{name}

Deletes a project secret by logical name. Cleartext is never returned on this path; only vault metadata endpoints expose references. Secrets are listed via [list-project-secrets.md](./list-project-secrets.md) and set via [upsert-project-secret.md](./upsert-project-secret.md).

## Route availability

`projectRuntimeH` block in `routes.go` (lines 152–156). Handler is constructed only when `deps.ListSecrets != nil` (`ProjectSecretsKey` configured in bootstrap → `projectsecretvault.New`).

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "update")` — `CanInProject(..., "project", "update")`

Route: `DELETE /v1/projects/{projectId}/secrets/{name}` → `projectRuntimeH.DeleteSecret`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `name` (secret logical name) |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`projectruntime.Handler.DeleteSecret`)

`handlers/projectruntime/secrets.go`:

1. `h.deleteSecret.Execute(ctx, secretsdelete.Command{ OrganizationID, ProjectID, Name })`
2. On error: `statusFor(err, http.StatusInternalServerError)` → **404** for `ErrProjectNotFound`, else **500**
3. Success: **204** No Content

## Use case (`secretsdelete.UseCase.Execute`)

`usecases/projects/resources/secrets/delete/delete_secret_execute.go`:

1. `projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)`
   - DB error → `get project: %w` → **500**
   - `p == nil` → `ErrProjectNotFound` → **404**
2. `vault.Delete(ctx, p.ID, cmd.Name)`
   - Error → `delete secret: %w` → **500**
   - Success even when no row matched (adapter issues `DELETE` without checking `RowsAffected`)

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.ProjectSecretVault` | `Delete` | `projectsecretvault/postgresql` — `DELETE FROM wsp_secrets WHERE project_id = $1 AND name = $2` |

Bootstrap: `secretsdelete.NewUseCase(projects, projectSecrets)` when vault key is configured.

## Effects

Removes ciphertext/metadata row from `wsp_secrets` when present.

## Response

- **204** No Content (including unknown secret name)
- **404** project not found
- **500** get/delete failures
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectruntime/secrets.go` |
| Use case | `usecases/projects/resources/secrets/delete/delete_secret_usecase.go` |
| Vault | `adapters/repositories/projectsecretvault/postgresql/vault.go` |
