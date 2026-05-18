# GET /v1/integrations/github/oauth/callback

**Public** browser redirect target when GitHub App OAuth callback URL points at the API instead of the workbench. Forwards the full query string to the configured frontend callback URL so the SPA can POST `code` + `state` to [complete-github-user-oauth](./complete-github-user-oauth.md).

## HTTP chain

Registered on the **root** `mux` — outside `authMw` and `orgMw`.

1. **Not applied:** `Recovery` wraps the `/v1/` subrouter (`protected` mux), not this route. Root-mux public paths (`/v1/auth/*`, `/v1/webhooks/*`, this callback) are outside Recovery.
2. GitHub redirect carries no Bearer token.

Registered when `integrationsH.UserOAuthEnabled()` and `oauthCallbackRedirectURL` is set (`UserOAuthDeps.OAuthCallbackRedirectURL`).

## Request

| Part | Detail |
|------|--------|
| Query | GitHub passthrough: typically `code`, `state` (and any other params GitHub sends) |
| Headers | None required |
| Body | None |

## Handler (`RedirectGitHubOAuthCallback`)

File: `handlers/integrations/user_oauth_redirect.go`

1. If `oauthCallbackRedirectURL` empty → `501`.
2. Parse frontend base URL; copy `r.URL.RawQuery` onto target.
3. `302 Found` redirect to workbench (e.g. `/integrations/github/oauth/callback?…`).

No use case — pure HTTP redirect shim.

## Effects

None server-side (no DB, no token exchange).

## Response

- `302` — redirect to frontend with preserved query
- `501` — redirect URL not configured
- `500` — malformed redirect URL config

## Code index

- Route: `routes.go` (public, before protected mux)
- Handler: `handlers/integrations/user_oauth_redirect.go`
- Config: `GitHubOAuthRedirectURL` in bootstrap / env
