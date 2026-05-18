# POST /v1/integrations/github/install/start

Starts the GitHub App installation flow for the authenticated Naoki user. The API returns a GitHub URL (with a signed `state` token); the browser follows it to install the App on an account or org. After GitHub redirects back, [complete-github-app-install](./complete-github-app-install.md) verifies the state and persists the installation.

Installations are **global** (not tenant-scoped): no `X-Organization-Id` is required or used for authorization. This is the first of two GitHub auth flows — the other is [user OAuth](./start-github-user-oauth.md), which is org-scoped and lets the user prove they can see specific repos.

## HTTP chain

Registered on the **auth-only** `protected` mux in `routes.go` — not under `orgMw`.

1. `middleware.Recovery()` — wraps the `/v1/` subrouter (`protected` mux). Public routes on the root mux (`/v1/auth/*`, `/v1/webhooks/*`, OAuth redirect) are not behind Recovery.
2. `authMw` (`middleware.Auth`) — validates `Authorization: Bearer <token>` via `output.AuthProvider.ValidateToken`; injects account into context.
3. **Not applied:** `orgMw`, RBAC `requirePerm` / `requirePrjPerm`.

Route is only registered when `integrationsH != nil` and install use cases are wired (`main.go` → `NewIntegrationsHandler`).

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization: Bearer …` (required) |
| Body | Optional JSON `StartGitHubInstallRequest`: `initiating_organization_id` — telemetry only; recorded in signed state, not used for auth (`dto.go`) |
| Validation | Body decode errors (except empty body) → `400`; missing account context → `401` |

## Handler (`StartGitHubInstall`)

File: `handlers/integrations/start_install.go`

1. Read account from `authctx.AccountFromContext`.
2. Decode optional body.
3. Call `startGitHubInstall.Execute` with `UserID` and `InitiatingOrganizationID`.
4. On success, `200` + `{ "redirect_url": "…" }`.

## Use case: `startinstall.Execute`

Package: `core/application/usecases/vcs/installations/start`

1. Require `UserID`; require configured `AppSlug`.
2. Generate random nonce (`crypto/rand`, base64url).
3. `InstallStateSigner.Sign` — payload: user id, nonce, expiry (+15m), optional initiating org id.
4. Build GitHub URL: `{BaseURL}/apps/{AppSlug}/installations/new?state=…` (default base `https://github.com`).

## Adapters (ports)

| Port | Role |
|------|------|
| `output.InstallStateSigner` | Sign install state token |

## Effects

No DB writes. Signed state is returned to the client inside `redirect_url` only.

## Response

- `200` — `{ "redirect_url": string }`
- `401` — missing/invalid bearer
- `400` — bad JSON body
- `500` — signer/config failure

## Code index

- Route: `adapters/httpapi/platform/routes.go`
- Handler: `handlers/integrations/start_install.go`, `dto.go`
- Use case: `usecases/vcs/installations/start/use_case.go`
- Wiring: `presentation/service/main.go`, `internal/bootstrap/bootstrap.go`
