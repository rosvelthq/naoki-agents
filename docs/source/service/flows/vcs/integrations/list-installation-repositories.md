# GET /v1/integrations/github/user/installations/{installationId}/repositories

Lists repositories the user can see under a GitHub installation, using the user OAuth token. Path `installationId` is the **provider-native** installation id (string), not Naoki's internal UUID. Typically called after [listing installations](./list-github-user-installations.md); the selected repos can then be [linked to a project](./link-repository-to-project.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → handler.

## Request

| Part | Detail |
|------|--------|
| Headers | Bearer, `X-Organization-Id` |
| Path | `installationId` — required; empty → `400` |

## Handler (`ListInstallationRepositories`)

File: `handlers/integrations/list_user_installations.go`

1. Read `installationId` from `r.PathValue("installationId")`.
2. `listInstallationRepositories.Execute({ UserID, ExternalInstallationID })`.
3. Map repos to DTO: `repo_id`, `full_name`, `private`, `admin`.

## Use case: `listinstallationrepositories.Execute`

1. Load GitHub identity for user (`GetByAccount`) — `ErrNoIdentity` if missing.
2. `VCSUserOAuthClient.ListInstallationRepositories(ctx, token, externalInstallationID)`.

## Adapters

Same identity + OAuth client ports as list installations.

## Effects

Read-only (live GitHub query).

## Response

- `200` — `{ "repositories": [...] }`
- `400` — missing installation id
- `403` — no GitHub identity
- `502` — provider error

## Code index

- Route: `routes.go`
- Handler: `list_user_installations.go` (`ListInstallationRepositories`)
- Use case: `usecases/vcs/resources/repositories/listforinstallation/listforinstallation_repositories_usecase.go`
