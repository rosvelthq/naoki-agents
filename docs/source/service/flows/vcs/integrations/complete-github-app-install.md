# GET /v1/integrations/github/install/callback

GitHub redirects the browser here after the user completes the [App installation flow](./start-github-app-install.md). Query params carry `state` and `installation_id`. The handler verifies state matches the authenticated user, fetches installation metadata from GitHub, upserts the global installation catalog row, then redirects to a configured success URL (or returns minimal JSON).

Once an installation exists in the catalog, users can [list its repositories](./list-installation-repositories.md) (after completing [user OAuth](./complete-github-user-oauth.md)) and [link repos to projects](./link-repository-to-project.md).

## HTTP chain

Auth-only `protected` mux — **no** `orgMw` (install flow must not require `X-Organization-Id`).

1. `Recovery` → `authMw` → handler.
2. **Not applied:** org membership, RBAC.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization: Bearer …` (required — user must still be logged in) |
| Query | `state` (signed token from start flow), `installation_id` (GitHub external id) |
| Body | None |

## Handler (`CompleteGitHubInstall`)

File: `handlers/integrations/install_callback.go`

1. Require account in context.
2. Read `state`, `installation_id` from query.
3. `completeGitHubInstall.Execute` with `AuthenticatedUserID`, state, external id.
4. On error: log server-side, `redirectStatus("error")` (no internal details to browser).
5. On success: `redirectStatus("ok", accountLogin)`.

`redirectStatus`: if `successRedirectURL` set → `303 See Other` to frontend with `?status=&account=`; else `200` JSON `{ "status", "account" }`.

## Use case: `completeinstall.Execute`

Package: `core/application/usecases/vcs/capabilities/installations/complete`

1. Validate state, external id, authenticated user id.
2. `InstallStateSigner.Verify` — reject if user id ≠ authenticated user.
3. `VCSAppClient.GetInstallation` — provider-verified metadata.
4. Set `InstalledByUserID` on installation from state payload user.
5. `VCSInstallationRepository.Upsert` — persist global catalog row.

## Adapters

| Port | Role |
|------|------|
| `output.InstallStateSigner` | Verify state |
| `output.VCSAppClient` | `GetInstallation(ctx, externalID)` |
| `output.VCSInstallationRepository` | `Upsert` → `vcs_installations` |

## Effects

- **DB:** upsert `vcs_installations` (provider + installation RID convergent; re-deliveries converge).
- **External:** GitHub App API read for installation.
- **No jobs** enqueued from this route.

## Response

- Success: `303` redirect or `200` JSON with `status: ok`, optional `account` (GitHub account login).
- Failure: `303`/`200` with `status: error` (or `401` if unauthenticated).
- Does not return `500` to browser on use-case failure (logged + error redirect).

## Code index

- Route: `routes.go` (auth-only `protected` mux)
- Handler: `handlers/integrations/install_callback.go`
- Use case: `usecases/vcs/capabilities/installations/complete/complete_installation_usecase.go`
