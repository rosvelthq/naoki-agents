# POST /v1/projects/{projectId}/repositories/initialize

Validates inputs and enqueues a `REPOSITORY_INITIALIZATION` job that creates a VCS repository from a template package and links it to the project. Template selection via [list-templates.md](./list-templates.md) and [get-template-package.md](./get-template-package.md); the worker side is [`repositoryinitialization/handler.go`](../../../../../../source/service/adapters/workers/repositoryinitialization/handler.go#L24).

## Entry

Repository creation UI or API client picks a template, provides a repo name, and gets back a job ID to poll.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("project", "update")` → `Initialize`. Registered only when `repositoriesH.InitializeRepositoryEnabled()`.

## Request

| Part | Detail |
|------|--------|
| Headers | Bearer, `X-Organization-Id` |
| Path | `projectId` |
| Body JSON | `installation_id` (optional — uses hosted VCS when empty), `template_id` (required), `name` (required, 1–100 chars, alphanumeric/`._-`, no `..`); optional `description`, `private` |

Handler applies additional name length validation: hosted repos (`installation_id` empty) subtract the `{orgID}__` prefix from the 100-char limit.

## Handler (`Initialize`)

File: `handlers/repositories/handler.go`

1. Decode body; validate `name`, `template_id` presence and name format.
2. Extract account, org, project from context/path.
3. `initializeRepository.Execute(Command{UserID, OrganizationID, ProjectID, InstallationID, TemplateID, Name, Description, Private})`.
4. Error mapping: `ErrProjectNotFound` / `ErrTemplateNotFound` / `ErrInstallationUnknown` → `404`; validation → `400`; other → `500`.
5. `202 Accepted` + `{ "job_id": "..." }`.

## Use case `vcs/repositories/initialize.Execute`

1. Validate required fields (user, org, project, template, name).
2. `ProjectRepository.GetByID(ctx, org, project)` → `ErrProjectNotFound`.
3. Resolve installation:
   - If `installation_id` empty: look up hosted VCS provider via `GetByInstallationRID`, prefix repo name with `{orgID}__`.
   - If `installation_id` provided: `GetByID` → `ErrInstallationUnknown`.
4. `TemplateRepository.GetByID(ctx, templateID)` → `ErrTemplateNotFound` (unlike marketplace endpoints, this looks up a specific version row by ID).
5. `dispatch.Enqueue(ctx, repositoryinitialization.JobRequest{…})` — idempotency `project:{id}:repository-initialization:{name}`, `MaxAttempts=1`, `LockKey=project:{id}` (see `library/jobenqueue/repositoryinitialization`).
6. Return `{ JobID }` from first stored job.

No transaction wrapper — the use case only validates and enqueues. Repository creation and linking happen in the worker.

## Adapters

| Port | Role |
|------|------|
| `ProjectRepository.GetByID` | Project gate |
| `VCSInstallationRepository.GetByInstallationRID` / `GetByID` | Installation resolve |
| `TemplateRepository.GetByID` | Template row lookup |
| `JobDispatchService` | Enqueue `REPOSITORY_INITIALIZATION` via `library/jobenqueue/repositoryinitialization` |

## Effects

- **DB:** one `orc_jobs` row with kind `REPOSITORY_INITIALIZATION`.
- **External:** none synchronously — VCS repository creation and project linking happen in the worker.
- **Job:** [`repositoryinitialization/handler.go`](../../../../../../source/service/adapters/workers/repositoryinitialization/handler.go#L24).

## Response

- `202 Accepted` — `{ "job_id": "..." }`
- `400` — validation (missing name/template, invalid name format, name too long)
- `404` — project / template / installation not found
- `401` / `403` — from middleware

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/repositories/handler.go` (`Initialize`) |
| Use case | `source/service/core/application/usecases/vcs/resources/repositories/initialize/initialize_repository_usecase.go` |
| Job doc | `docs/source/service/flows/jobs/run-naokifile-evaluation.md` |
