# PUT /v1/projects/{projectId}/secrets/{name}

Stores or rotates a project secret: logical `name` in path, `reference` plus cleartext `value` in body. Response returns metadata only (`name`, `reference`); the API never echoes the value. List current secrets via [list-project-secrets.md](./list-project-secrets.md); remove via [delete-project-secret.md](./delete-project-secret.md).

## Route availability

`projectRuntimeH` routes in `routes.go` (lines 152–156). Requires vault bootstrap (`ProjectSecretsKey` → `projectsecretvault.New`); otherwise `projectRuntimeH` is nil and routes are not registered.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "update")` — `CanInProject(..., "project", "update")`

Route: `PUT /v1/projects/{projectId}/secrets/{name}` → `projectRuntimeH.UpsertSecret`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `name` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | `{ "reference": string, "value": string }` (`UpsertSecretRequest`) |
| Decode | invalid JSON → **400** before use case |

## Handler (`projectruntime.Handler.UpsertSecret`)

`handlers/projectruntime/secrets.go`:

1. Decode body
2. `h.upsertSecret.Execute(ctx, secretsupsert.Command{ OrganizationID, ProjectID, Name, Reference, Value })`
3. On error: `statusFor(err, http.StatusBadRequest)` → **404** if `ErrProjectNotFound`, else **400**
4. Success: **200** `UpsertSecretResponse` `{ "name", "reference" }`

## Use case (`secretsupsert.UseCase.Execute`)

`usecases/projects/resources/secrets/upsert/upsert_secret_execute.go`:

1. `nameRE` — `^[A-Za-z_][A-Za-z0-9_]*$` — fail → `invalid secret name` → **400**
2. `strings.TrimSpace(cmd.Reference)` empty → `reference is required` → **400**
3. `cmd.Value == ""` → `value is required` → **400**
4. `projects.GetByID` — nil → `ErrProjectNotFound` → **404**; DB error → **400**
5. `vault.Put(ctx, p.ID, name, ref, value)` — `pgp_sym_encrypt` upsert on `wsp_secrets` — error → `put secret: %w` → **400**

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.ProjectSecretVault` | `Put` | `projectsecretvault/postgresql` — `INSERT ... ON CONFLICT (project_id, name) DO UPDATE` sets `rotated_at` on conflict |

Bootstrap: `secretsupsert.NewUseCase(projects, projectSecrets)`.

## Effects

Writes encrypted ciphertext and `key_id` to `wsp_secrets`; updates `reference` and rotation timestamp on name conflict.

## Response

- **200** `{ "name", "reference" }` (no `value`, no `key_id` on this endpoint)
- **400** validation, JSON decode, or vault/lookup errors (except not-found sentinel)
- **404** project not found
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectruntime/secrets.go` |
| DTO | `handlers/projectruntime/dto.go` |
| Use case | `usecases/projects/resources/secrets/upsert/upsert_secret_usecase.go` |
| Vault | `adapters/repositories/projectsecretvault/postgresql/vault.go` |
