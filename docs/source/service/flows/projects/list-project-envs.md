# GET /v1/projects/{projectId}/envs

Lists plaintext project environment variables used for NAOKIFILE `WORKFLOWS.ENVIRONMENT.VARIABLES` resolution. Handler package: `projectruntime`. Envs are set via [upsert-project-env.md](./upsert-project-env.md) and removed via [delete-project-env.md](./delete-project-env.md).

## Route availability

Registered only when `projectRuntimeH != nil` in `RegisterRoutes` (`routes.go` lines 144–159). In `main.go`, `NewProjectRuntimeHandler` is built when `deps.ListSecrets != nil`, which requires `ProjectSecretsKey` in bootstrap (`projectsecretvault` init). **Envs use cases are always wired**, but HTTP routes for envs are behind the same `projectRuntimeH` gate as secrets.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("project", "read")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Headers | `Authorization`, `X-Organization-Id` |

## Handler (`projectruntime.Handler.ListEnvs`)

`handlers/projectruntime/envs.go`:

1. `h.listEnvs.Execute(ctx, envslist.Command{ OrganizationID: h.organizationID(r), ProjectID })`
2. `statusFor(err, 500)` — `projecterrs.ErrProjectNotFound` → **404**
3. **200** `{ "envs": [{ "name", "value" }] }` sorted by name in use case

## Use case (`envslist.UseCase.Execute`)

`usecases/projects/resources/envs/list/list_envs_execute.go`:

1. `projects.GetByID(org, project)` — nil → `projecterrs.ErrProjectNotFound`
2. `envs.ListByProject(ctx, p.ID)` → `output.ProjectEnvRepository`
3. Sort items by name ascending

## Adapters

- `projectEnvs := projectenvrepo.NewRepository(pg)` — table `project_envs`
- `envsLs := envslist.NewUseCase(projects, projectEnvs)`

## Effects

Read-only.

## Response

- **200** env list with cleartext values
- **404** project not found
- **500** other failures

## Code index

| Handler | `handlers/projectruntime/envs.go` |
| Handler helper | `handlers/projectruntime/handler.go` (`statusFor`) |
| Use case | `usecases/projects/resources/envs/list/list_envs_usecase.go` |
| Repo | `adapters/repositories/projectenvrepository/postgresql/` |
