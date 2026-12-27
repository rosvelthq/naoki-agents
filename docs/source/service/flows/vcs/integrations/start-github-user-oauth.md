# POST /v1/integrations/github/oauth/start

Starts GitHub **user** OAuth for the current Naoki account within an organization. Returns an authorize URL with signed state binding user + organization. GitHub redirects the browser to the [public callback](./redirect-github-oauth-callback.md), which bounces to the frontend; the frontend then POSTs to [complete-github-user-oauth](./complete-github-user-oauth.md) to exchange the code for a token.

This is the second of two GitHub auth flows. Unlike [App installation](./start-github-app-install.md) (global, lets Naoki see repos), user OAuth is org-scoped and proves the **user** can see repos — it's required before [listing installations](./list-github-user-installations.md), [listing repos](./list-installation-repositories.md), and [linking repos to projects](./link-repository-to-project.md).

## HTTP chain

Org-scoped: registered on `orgProtected`, reached via `orgMw(orgProtected)` from `protected` mux.

1. `Recovery` → `authMw` → `orgMw` (`middleware.Organization`) → handler.
2. **Not applied:** `requirePerm` / `requirePrjPerm` on this route.

`orgMw`: requires `X-Organization-Id` (UUID), verifies membership via `OrganizationRepository.IsMember`, injects org id into context.

Route registered only when `integrationsH.UserOAuthEnabled()` (`startUserOAuth` and `completeUserOAuth` both wired).

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization: Bearer …`, `X-Organization-Id: <uuid>` |
| Body | Optional `organization_id` — if present must match header or `400` |
| Validation | Missing org context → `400`; not configured → `501` |

## Handler (`StartGitHubUserOAuth`)

File: `handlers/integrations/start_user_oauth.go`

1. Guard `startUserOAuth != nil`.
2. Account + org from context (header authoritative).
3. `startUserOAuth.Execute({ UserID, OrganizationID })`.
4. `200` + `{ "redirect_url": "…" }`.

## Use case: `startuseroauth.Execute`

Package: `core/application/usecases/vcs/capabilities/oauth/start`

1. Require user and organization ids.
2. Random nonce; `OAuthStateSigner.Sign` — user, org, nonce, +15m expiry.
3. `VCSUserOAuthClient.AuthorizeURL(state)` — GitHub authorize URL.

## Adapters

| Port | Role |
|------|------|
| `output.OAuthStateSigner` | Sign OAuth state |
| `output.VCSUserOAuthClient` | Build authorize URL |

## Effects

No DB writes until OAuth completes (`complete-github-user-oauth.md`).

## Response

- `200` — `{ "redirect_url": string }`
- `400` — missing org / org mismatch
- `401` — no bearer
- `501` — user OAuth not configured
- `500` — sign/URL failure

## Code index

- Route: `routes.go` (`orgProtected` + prefix mount)
- Handler: `handlers/integrations/start_user_oauth.go`
- Use case: `usecases/vcs/capabilities/oauth/start/start_oauth_usecase.go`
