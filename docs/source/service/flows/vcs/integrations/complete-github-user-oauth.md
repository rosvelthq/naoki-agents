# POST /v1/integrations/github/oauth/complete

Completes GitHub user OAuth after the workbench callback page receives `code` and `state` from GitHub (via the [public redirect](./redirect-github-oauth-callback.md)). Requires Bearer token **and** matching signed state so an intercepted state cannot bind a token to another Naoki account. Organization is recovered from the state signed in [start-github-user-oauth](./start-github-user-oauth.md) — **no** `X-Organization-Id` on this route.

Once complete, the user has a GitHub identity row and can [list their installations](./list-github-user-installations.md) and [list repos](./list-installation-repositories.md).

## HTTP chain

Auth-only `protected` mux (same as install start/callback).

1. `Recovery` → `authMw` → handler.
2. **Not applied:** `orgMw`, RBAC.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization: Bearer …` |
| Body | `CompleteGitHubUserOAuthRequest`: `code`, `state` (both required) |

## Handler (`CompleteGitHubUserOAuth`)

File: `handlers/integrations/user_oauth_callback.go`

1. Guard `completeUserOAuth != nil`.
2. Require account context.
3. Decode body; validate `code` and `state`.
4. `completeUserOAuth.Execute` with authenticated user id.
5. On failure: log, `400` generic `"oauth exchange failed"`.
6. On success: `200` `{ "status": "ok", "login", "organization_id" }`.

## Use case: `completeuseroauth.Execute`

Package: `core/application/usecases/vcs/capabilities/oauth/complete`

1. Verify state; ensure `payload.UserID == AuthenticatedUserID`.
2. `VCSUserOAuthClient.ExchangeCode(ctx, code)` → access token + GitHub user id/login.
3. `VCSUserIdentityRepository.Upsert` — `vcs_identities` for provider GitHub.

Returns organization id from state payload (organization that started OAuth).

## Adapters

| Port | Role |
|------|------|
| `output.OAuthStateSigner` | `Verify` |
| `output.VCSUserOAuthClient` | `ExchangeCode` |
| `output.VCSUserIdentityRepository` | `Upsert` identity row |

## Effects

- **DB:** upsert GitHub user identity linked to Naoki account.
- **No jobs.**

## Response

- `200` — `status`, `login`, `organization_id`
- `400` — missing fields / exchange failed
- `401` — no bearer
- `501` — OAuth not configured

## Code index

- Route: `routes.go`
- Handler: `handlers/integrations/user_oauth_callback.go`
- Use case: `usecases/vcs/capabilities/oauth/complete/complete_oauth_usecase.go`
- Frontend: `workbench/.../GitHubOAuthCallbackPage.tsx` POSTs here after redirect
