# POST /v1/projects/{projectId}/repository-links

Binds a GitHub repository to a project after live verification that the user can see the repo under the given installation. Requires a completed [App installation](./complete-github-app-install.md) and [user OAuth identity](./complete-github-user-oauth.md). Persists repo + link in one transaction and enqueues NAOKIFILE evaluation for the new link.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePrjPerm("project", "update")` → handler.

## Request

| Part | Detail |
|------|--------|
| Headers | Bearer, `X-Organization-Id` |
| Path | `projectId` |
| Body | `external_installation_id`, `repo_id` (required); optional `require_admin` |

## Handler (`LinkRepository`)

File: `handlers/integrations/link_repository.go`

1. Account, org, project id from context/path.
2. Decode body; validate installation id + repo id.
3. `linkRepository.Execute` — map errors via `writeLinkError` (`403`/`404`/`409`).

## Use case: `linkrepository.Execute`

1. `ProjectRepository.GetByID(org, project)` — `ErrProjectNotFound` if missing.
2. Load user GitHub identity — `ErrNoIdentity` if absent.
3. `VCSInstallationRepository.GetByInstallationRID(GitHub, externalId)`; if nil, **backfill** from `ListUserInstallations` + `Upsert` when user still sees installation on GitHub.
4. `VCSUserOAuthClient.ListInstallationRepositories` — prove user sees `repo_id` now; `ErrRepoNotLinkable` if not; `ErrPermissionTooLow` if `RequireAdmin` and not admin.
5. **Transaction** (`TxManager.Begin`):
   - `VCSRepositoryRepository.Upsert` — repo row under installation
   - `VCSRepositoryLinkRepository.ExistsByProjectAndRepository` — `ErrAlreadyLinked` if duplicate (**no quota check**)
   - `EntitlementsService.Check` with `FeatureRepositories`, requested 1, `proj.OrganizationID`, using `txCtx`. Limit reached → **402**; link is not created
   - `VCSRepositoryLinkRepository.Create` — project link with default branch snapshot
   - `jobDispatch.Enqueue(txCtx, naokifileenqueue.JobRequest{RepositoryID: repo.ID})` — NAOKIFILE job
6. `Commit`.

## Adapters

| Port | Methods |
|------|---------|
| `ProjectRepository` | `GetByID` |
| `VCSUserIdentityRepository` | `GetByAccount` |
| `VCSInstallationRepository` | `GetByInstallationRID`, `Upsert` |
| `VCSUserOAuthClient` | `ListUserInstallations`, `ListInstallationRepositories` |
| `VCSRepositoryRepository` | `Upsert` |
| `VCSRepositoryLinkRepository` | `ExistsByProjectAndRepository`, `Create` |
| `TxManager` | `Begin` / commit |
| `JobDispatchService` | `Enqueue` → `library/jobenqueue/naokifileevaluation.JobRequest` |

## Effects

- **DB:** `vcs_repositories`, `vcs_links` (names per schema).
- **Job:** [NAOKIFILE evaluation](../../jobs/run-naokifile-evaluation.md) — enqueued in same tx as link insert (`idempotencySuffix` empty).

## Response

- `201` — `link_id`, `project_id`, `organization_id`, `installation_id` (Naoki internal UUID), `repo_id`, `repo_full_name`
- `402` — `{ "error": "plan limit reached", "code": "plan_limit_reached", "feature": "repositories", "limit", "current" }`
- `403` — no identity / not linkable / permission
- `404` — project or unknown installation in catalog
- `409` — already linked

## Code index

- Route: `routes.go`
- Handler: `link_repository.go`
- Use case: `usecases/vcs/resources/links/create/create_link_usecase.go`
