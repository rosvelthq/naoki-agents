# GET /v1/integrations/github/user/installations

Lists GitHub App installations visible to the caller via their **user OAuth token** (not Naoki's global catalog). Requires a completed [user OAuth identity](./complete-github-user-oauth.md). Used by the workbench to pick an installation before [listing its repos](./list-installation-repositories.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → handler. No RBAC wrapper on this route.

Requires `X-Organization-Id` (org membership) even though listing is keyed by user identity — keeps integration UI in organization context.

## Request

| Part | Detail |
|------|--------|
| Headers | Bearer, `X-Organization-Id` |
| Path/query/body | None |

## Handler (`ListUserInstallations`)

File: `handlers/integrations/list_user_installations.go`

1. `listUserInstallations.Execute({ UserID })`.
2. Map to `UserInstallationDTO` (external id as string).
3. `200` + `{ "installations": [...] }`.

## Use case: `listuserinstallations.Execute`

1. `VCSUserIdentityRepository.GetByAccount(user, GitHub)` — if nil → `ErrNoIdentity`.
2. `VCSUserOAuthClient.ListUserInstallations(ctx, accessToken)` — live GitHub API.

## Adapters

| Port | Method |
|------|--------|
| `VCSUserIdentityRepository` | `GetByAccount` |
| `VCSUserOAuthClient` | `ListUserInstallations` |

## Effects

Read-only; no DB writes on this route.

## Response

- `200` — installations with `external_id`, `account_id`, `account_login`, `account_type`, `status`
- `403` — `"connect GitHub first"` (`ErrNoIdentity`)
- `502` — GitHub API failure
- `501` / `401` — not configured / unauthenticated

## Code index

- Route: `routes.go` (`orgProtected`)
- Handler: `list_user_installations.go`
- Use case: `usecases/vcs/resources/installations/list/list_installations_usecase.go`
