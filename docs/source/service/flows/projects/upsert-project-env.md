# PUT /v1/projects/{projectId}/envs/{name}

Creates or updates one plaintext project environment variable. The env key comes from the path; the value from JSON. List current envs via [list-project-envs.md](./list-project-envs.md); remove via [delete-project-env.md](./delete-project-env.md).

## Route availability

Part of `projectRuntimeH` in `routes.go` (lines 146–150), registered only when `projectRuntimeH != nil` (same gate as secrets — see `list-project-envs.md`).

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "update")` — `CanInProject(..., "project", "update")`

Route: `PUT /v1/projects/{projectId}/envs/{name}` → `projectRuntimeH.UpsertEnv`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `name` (env key) |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | `{ "value": string }` (`UpsertEnvRequest`) |
| Decode | `httputil.DecodeBody` failure → **400** before use case |

## Handler (`projectruntime.Handler.UpsertEnv`)

`handlers/projectruntime/envs.go`:

1. Decode `UpsertEnvRequest` — invalid JSON → **400**
2. `h.upsertEnv.Execute(ctx, envsupsert.Command{ OrganizationID, ProjectID, Name: r.PathValue("name"), Value })`
3. On error: `statusFor(err, http.StatusBadRequest)` → **404** if `ErrProjectNotFound`, else **400**
4. Success: **200** `EnvDTO` `{ "name", "value" }`

## Use case (`envsupsert.UseCase.Execute`)

`usecases/projects/resources/envs/upsert/upsert_env_execute.go`:

1. `envNameRE.MatchString(cmd.Name)` — pattern `^[A-Za-z_][A-Za-z0-9_]*$` — fail → `invalid env name: %q` → handler **400**
2. `projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)`
   - DB error → `get project: %w` → **400**
   - `p == nil` → `ErrProjectNotFound` → **404**
3. `envs.Upsert(ctx, projectenv.Env{ ProjectID: p.ID, Name, Value })`
   - Error → `upsert env: %w` → **400**
4. Return `Response{Name, Value}`

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` |
| `output.ProjectEnvRepository` | `Upsert` | `projectenvrepository/postgresql` — `INSERT INTO wsp_envs ... ON CONFLICT (project_id, name) DO UPDATE` |

Bootstrap: `envsupsert.NewUseCase(projects, projectEnvs)`.

## Effects

Upserts row in `wsp_envs` (cleartext `value` stored; visible on list/get env endpoints).

## Response

- **200** `{ "name", "value" }`
- **400** invalid env name, JSON decode, or upsert/lookup errors (except not-found sentinel)
- **404** project not found (`ErrProjectNotFound`)
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectruntime/envs.go` |
| DTO | `handlers/projectruntime/dto.go` |
| Use case | `usecases/projects/resources/envs/upsert/upsert_env_usecase.go` |
| Env repo | `adapters/repositories/projectenvrepository/postgresql/repository.go` |
