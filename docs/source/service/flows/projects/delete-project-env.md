# DELETE /v1/projects/{projectId}/envs/{name}

Removes one plaintext project environment variable by key. Used to drop overrides from NAOKIFILE `WORKFLOWS.ENVIRONMENT` resolution. Envs are listed via [list-project-envs.md](./list-project-envs.md) and set via [upsert-project-env.md](./upsert-project-env.md).

## Route availability

Registered on `projectRuntimeH` in `routes.go` (lines 146–150), only when `projectRuntimeH != nil`. `main.go` builds `NewProjectRuntimeHandler` when `deps.ListSecrets != nil` (requires `ProjectSecretsKey` / vault bootstrap). Env use cases are always wired in bootstrap, but HTTP routes share the runtime handler gate with secrets.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("project", "update")` — `CanInProject(..., "project", "update")`

Route: `DELETE /v1/projects/{projectId}/envs/{name}` → `projectRuntimeH.DeleteEnv`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `name` (env key) |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`projectruntime.Handler.DeleteEnv`)

`handlers/projectruntime/envs.go`:

1. `h.deleteEnv.Execute(ctx, envsdelete.Command{ OrganizationID: h.organizationID(r), ProjectID, Name })`
2. On error: `httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())`
3. Success: `w.WriteHeader(204)` (no JSON body)

`statusFor` (`handler.go`): `errors.Is(err, projecterrs.ErrProjectNotFound)` → **404**; all other errors → **500** (default passed in).

## Use case (`envsdelete.UseCase.Execute`)

`usecases/projects/resources/envs/delete/delete_env_execute.go`:

1. `projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)`
   - DB error → `fmt.Errorf("get project: %w", err)` → handler **500**
   - `p == nil` → `fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, cmd.ProjectID)` → handler **404**
2. `envs.Delete(ctx, p.ID, cmd.Name)`
   - Error → `fmt.Errorf("delete env: %w", err)` → handler **500**
   - Success → empty `Response` (adapter does not treat missing row as error)

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRepository` | `GetByID` | `projectrepository/postgresql` — org-scoped project row |
| `output.ProjectEnvRepository` | `Delete` | `projectenvrepository/postgresql` — `DELETE FROM wsp_envs WHERE project_id = $1 AND name = $2` |

Bootstrap: `envsdelete.NewUseCase(projects, projectEnvs)` with `projectEnvs := projectenvrepo.NewRepository(pg)`.

## Effects

Deletes matching row in `wsp_envs` when present; idempotent at HTTP layer (missing env name still yields **204**).

## Response

- **204** No Content
- **404** project not found (`ErrProjectNotFound`)
- **500** get/delete failures
- **401** / **403** from auth or `requirePrjPerm`

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectruntime/envs.go` |
| Status helper | `handlers/projectruntime/handler.go` (`statusFor`) |
| Use case | `usecases/projects/resources/envs/delete/delete_env_usecase.go` |
| Errors | `usecases/projects/projecterrs/errors.go` |
| Env repo | `adapters/repositories/projectenvrepository/postgresql/repository.go` |
