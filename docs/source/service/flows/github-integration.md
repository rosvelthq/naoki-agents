# Flow: GitHub integration

Three related flows live here. They are easy to confuse because they all involve GitHub, OAuth-looking URLs, and signed state. Read this as three independent stories:

1. **App install** — an org admin installs the Naoki GitHub App on their GitHub org. Creates a `vcs_installations` row.
2. **User OAuth** — an individual user links their GitHub identity to their Naoki account. Creates a `vcs_user_identities` row.
3. **Repository link** — a user picks one of the installation's repos and attaches it to a Naoki project. Creates a `vcs_repository_links` row.

Each has a separate secret, a separate callback URL, and a separate use case.

## Secrets, keys, and what they are for

| Variable | Used by |
|---|---|
| `GITHUB_APP_ID`, `GITHUB_APP_SLUG`, `GITHUB_PRIVATE_KEY_PATH` | Signing app-level JWTs for calling GitHub as the app. |
| `GITHUB_WEBHOOK_SECRET` | Verifying webhook payload signatures from GitHub. |
| `GITHUB_INSTALL_STATE_SECRET` | HMAC-signing the `state` parameter on the **install** flow. |
| `GITHUB_INSTALL_SUCCESS_REDIRECT_URL` | Where to send the browser after a successful install. |
| `GITHUB_OAUTH_CLIENT_ID`, `GITHUB_OAUTH_CLIENT_SECRET` | User OAuth (distinct from the App). |
| `GITHUB_OAUTH_REDIRECT_URL`, `GITHUB_OAUTH_SCOPE` | User OAuth redirect + scope. |
| `GITHUB_OAUTH_STATE_SECRET` | HMAC-signing the `state` parameter on the **user OAuth** flow. |

These are all per-environment. See [environments.md](../environments.md).

## 1. App install

### Trigger
```
POST /v1/integrations/github/install/start
```

### Path

1. **`startinstall` use case** (`usecases/integrations/github/startinstall/`):
   - Builds an install URL `https://github.com/apps/<slug>/installations/new?state=<signed>`.
   - The `state` is HMAC-signed with `GITHUB_INSTALL_STATE_SECRET` and includes the requesting account id and a short expiry.
   - Returns the URL.

2. The browser goes to GitHub. The user picks an org, selects repos, confirms.

3. GitHub redirects to:
   ```
   GET /v1/integrations/github/install/callback?code=...&installation_id=...&state=...
   ```

4. **`completeinstall` use case** (`usecases/integrations/github/completeinstall/`):
   - Verifies the state signature and expiry.
   - Calls `VCSProvider.GetInstallation(installationID)` (uses an app-level JWT) to fetch the provider-native install record.
   - Upserts a `vcs_installations` row: `external_id = installationID`, `account_login`, `account_type`, `status = 'active'`, `installed_by_user_id = <authenticated account>`.
   - Redirects the browser to `GITHUB_INSTALL_SUCCESS_REDIRECT_URL`.

### Result
One row in `vcs_installations`. The installation can now mint tokens scoped to its repos; Naoki uses those tokens to clone.

## 2. User OAuth

### Trigger
```
POST /v1/integrations/github/oauth/start
```

### Path

1. **`startuseroauth` use case**: builds a `https://github.com/login/oauth/authorize?...` URL with a `state` signed by `GITHUB_OAUTH_STATE_SECRET`.
2. GitHub redirects to `GET /v1/integrations/github/oauth/callback?code=...&state=...`.
3. **`completeuseroauth` use case**:
   - Verifies state.
   - Exchanges the code for a user access token.
   - Fetches the GitHub user via the VCS provider.
   - Inserts or updates `vcs_user_identities` with `account_id = <authenticated account>`, `external_id`, `external_login`.

### Result
The Naoki account has a linked GitHub identity. The UI can show "Logged in as @octocat" and offer to link repos.

## 3. Repository link

### Path

1. `GET /v1/integrations/github/user/installations` → `listuserinstallations` use case. Returns installations that the user's GitHub identity can access.
2. `GET /v1/integrations/github/user/installations/{id}/repositories` → `listinstallationrepositories` use case. Returns repos inside a specific installation.
3. `POST /v1/projects/{projectId}/repository-links` → `linkrepository` use case.
   - Validates the project belongs to the caller's org.
   - Inserts `vcs_repository_links` with `organization_id`, `project_id`, `installation_id`, `repo_id`, `repo_full_name`, `default_branch`.
   - Unique on `(project_id, installation_id, repo_id)` — linking the same repo twice is a no-op/409.

### Result
When this project's tickets are evaluated, the worker will clone this repo (plus any siblings linked to the same project).

## Webhooks

### Trigger
```
POST /v1/webhooks/github
X-GitHub-Event: <event>
X-Hub-Signature-256: sha256=...
```

### Path

1. **Webhook handler** verifies the HMAC using `GITHUB_WEBHOOK_SECRET`. Invalid → 401.
2. Dispatches by event type to the matching use case:

| Event | Use case |
|---|---|
| `installation` | `usecases/integrations/github/webhooks/installationevent` |
| `pull_request` | `usecases/integrations/github/webhooks/pullrequestevent` |
| `pull_request_review` | `usecases/integrations/github/webhooks/pullrequestreviewevent` |
| `pull_request_review_comment` | `usecases/integrations/github/webhooks/pullrequestreviewcommentevent` |
| `issue_comment` | `usecases/integrations/github/webhooks/issuecommentevent` |
| `push` | `usecases/integrations/github/webhooks/pushevent` (often dispatches to the queue for async processing) |

Most of the per-event logic is currently scaffolding: the handlers verify and acknowledge; downstream behaviour is still being filled in.

3. The handler returns 200 fast. GitHub retries on non-2xx, so slow work must go through the queue.

## Token lifecycle

- App-level JWT: generated on the fly from the private key, used for calls that do not need a specific installation (e.g. list installations).
- Installation token: minted by the GitHub App JWT against a specific `installation_id`. Cached per-installation with a safety margin before expiry. Used for repo clones and the per-install API calls. Never stored in the database.
- User OAuth token: stored (encrypted at rest — see `vcs_user_identities` migration) only if we need long-lived user access; otherwise ephemeral.

## Multi-environment reminders

- Use a **different GitHub App per environment**. Different App ID, private key, webhook secret, and callback URL.
- Rotating production's webhook secret must not affect staging. Each env loads its own `GITHUB_WEBHOOK_SECRET`.
- The install success redirect URL must point to the **same** environment's front-end; otherwise the browser ends the flow on the wrong origin.

Full matrix in [environments.md](../environments.md).
