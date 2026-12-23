# GET /v1/projects/{projectId}/repository-links

Returns persisted repository links for a project within the current organization. Created via [link-repository-to-project](./link-repository-to-project.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePrjPerm("project", "read")` → handler.

## Request

| Part | Detail |
|------|--------|
| Headers | Bearer, `X-Organization-Id` |
| Path | `projectId` |

## Handler (`ListRepositoryLinks`)

File: `handlers/integrations/link_repository.go`

1. Org id from context; path `projectId`.
2. `listRepositoryLinks.Execute({ OrganizationID, ProjectID })`.
3. Map links to `RepositoryLinkDTO` (UTC timestamps).

Handler does not require account in context (RBAC + org gate access).

## Use case: `listrepositorylinks.Execute`

1. `ProjectRepository.GetByID` — `ErrProjectNotFound`.
2. `VCSRepositoryLinkRepository.ListByProjectWithRepo(projectId)`.
3. For each link, resolve provider via cached `VCSInstallationRepository.GetByID(installation_id)`.

## Adapters

| Port | Methods |
|------|---------|
| `ProjectRepository` | `GetByID` |
| `VCSRepositoryLinkRepository` | `ListByProjectWithRepo` |
| `VCSInstallationRepository` | `GetByID` (per distinct installation) |

## Effects

Read-only.

## Response

- `200` — `{ "links": [{ id, project_id, installation_id, provider, repo_id, repo_full_name, created_by_user_id, created_at }] }`
- `404` — project not in org
- `400` — missing org/project

## Code index

- Route: `routes.go`
- Handler: `link_repository.go` (`ListRepositoryLinks`)
- Use case: `usecases/vcs/resources/links/list/list_links_usecase.go`
