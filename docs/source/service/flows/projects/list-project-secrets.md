# GET /v1/projects/{projectId}/secrets

Returns secret **metadata** for a project (name, reference, key id, timestamps). Cleartext values are never returned; vault `Resolve` is server-side at job start only. Secrets are set via [upsert-project-secret.md](./upsert-project-secret.md) and removed via [delete-project-secret.md](./delete-project-secret.md).

## Route availability

Part of `projectRuntimeH` block in `routes.go`, registered when `projectRuntimeH != nil`. `main.go` only constructs the handler when `deps.ListSecrets != nil` (requires `ProjectSecretsKey` / `projectsecretvault` in bootstrap).

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("project", "read")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |

## Handler (`projectruntime.Handler.ListSecrets`)

`handlers/projectruntime/secrets.go`:

1. `h.listSecrets.Execute(ctx, secretslist.Command{ OrganizationID, ProjectID })`
2. `statusFor(err, 500)`
3. Map to `SecretDTO` (includes `key_id`, `created_at`, `rotated_at`)
4. **200** `{ "secrets": [...] }`

## Use case (`secretslist.UseCase.Execute`)

`usecases/projects/resources/secrets/list/list_secrets_execute.go`:

1. `projects.GetByID` — nil → `ErrProjectNotFound`
2. `vault.ListMetadata(ctx, p.ID)` → `output.ProjectSecretVault`
3. Sort by name

## Adapters

- `projectSecrets := projectsecretvault.New(pg, cfg.ProjectSecretsKey, …)` when key configured
- `secretslist.NewUseCase(projects, projectSecrets)`

## Effects

Read-only metadata query against vault storage.

## Response

- **200** secrets array without `value` field
- **404** project not found
- **500** vault/list errors

## Code index

| Handler | `handlers/projectruntime/secrets.go` |
| DTO | `handlers/projectruntime/dto.go` |
| Use case | `usecases/projects/resources/secrets/list/list_secrets_usecase.go` |
| Vault | `adapters/repositories/projectsecretvault/` (package under adapters) |
