# POST /v1/webhooks/github

Public endpoint for GitHub App webhooks. Authenticates via `X-Hub-Signature-256` (HMAC-SHA256 of raw body with webhook secret). Parses payload by `X-GitHub-Event`, dispatches to typed use cases. Push events trigger [run-naokifile-evaluation.md](../../jobs/run-naokifile-evaluation.md) and [process-github-push-queue.md](../../jobs/process-github-push-queue.md). Always acks with `200` for unknown/ignored events so GitHub stops retrying.

## HTTP chain

Registered on **root** `mux` — no `middleware.Recovery()` on this path (only `/v1/` uses it in `routes.go`). No Bearer, no org header.

Skipped entirely when `webhooksH == nil` (webhooks disabled in bootstrap).

## Request

| Part | Detail |
|------|--------|
| Headers | `X-Hub-Signature-256` (required for acceptance), `X-GitHub-Event`, `X-GitHub-Delivery` |
| Body | Raw JSON event payload (not logged — PII / large repo lists) |

`gh.ValidatePayload` → `401` if signature invalid. `gh.ParseWebHook` → `400` if parse fails.

## Handler (`GitHub`)

File: `handlers/webhooks/github.go`

1. Validate signature with `githubSecret`.
2. Parse webhook by event type.
3. `switch` on concrete event type (see table).
4. Dispatch errors on handled types → `500` `"dispatch failed"`.
5. Success path: log metadata, `200` `{ "status": "accepted" }`.

Nil use-case pointers: handler still returns `200` (forward-compatible wiring).

## Event dispatch table

| `X-GitHub-Event` (parsed type) | Use case | Behavior today |
|-------------------------------|----------|----------------|
| `installation` | `installationevent.Execute` | Upsert `vcs_installations` lifecycle (`created`/`suspend`/`deleted`/…); preserves `installed_by_user_id` via COALESCE; ignores repo list on payload |
| `installation_repositories` | — | Log + `200` only; no DB (no repo cache) |
| `pull_request` | `pullrequestevent.Execute` | **No-op** (logs action/repo/PR) — IP-195+ |
| `pull_request_review` | `pullrequestreviewevent.Execute` | **No-op** |
| `pull_request_review_comment` | `pullrequestreviewcommentevent.Execute` | **No-op** |
| `issue_comment` | `issuecommentevent.Execute` | **No-op** |
| `push` | `pushevent.Execute` | See below |
| *(other)* | — | Log ignored event, `200` |

### `push` branch (`pushevent.Execute`)

Two independent paths (`usecases/vcs/capabilities/webhooks/push/push_webhook_usecase.go`):

1. **NAOKIFILE re-evaluation** (when `enqueue`, `installations`, `repos` wired): if push ref is default branch of a known linked repo → `EnqueueEvaluation(repoID, headSHA)`. Details: [run-naokifile-evaluation.md](../../jobs/run-naokifile-evaluation.md).
2. **Async dispatch** (when `GitHubPushQueue` wired): non-blocking enqueue to in-memory channel; worker: [process-github-push-queue.md](../../jobs/process-github-push-queue.md). If queue full → `ErrPushQueueFull` → webhook `500`.

If `dispatch` nil, push is validated and logged synchronously (no-op).

## Use case highlights

**Installation** (`installationevent`): map action → status (`active` / `suspended` / `deleted`); `VCSInstallationRepository.Upsert`. Unknown actions treated as active refresh.

**Push** (`pushevent`): `maybeEnqueueReevaluation` silent-skips unknown installation/repo/non-default-branch; then `Dispatcher.Dispatch` if set.

## Adapters

| Event | Ports |
|-------|-------|
| installation | `VCSInstallationRepository.Upsert` |
| push (eval) | `VCSInstallationRepository.GetByInstallationRID`, `VCSRepositoryRepository.GetByInstallationAndRID`, `JobDispatchService.Enqueue` (`naokifileevaluation.JobRequest`, suffix = head SHA) |
| push (queue) | `workers.GitHubPushQueue.Dispatch` |

## Effects

- DB writes on `installation` events only (plus job rows from push eval path).
- Jobs: [NAOKIFILE_EVALUATION](../../jobs/run-naokifile-evaluation.md) (linked repos, default branch push); [push worker queue](../../jobs/process-github-push-queue.md) (stub — dispatch only, no clone/ticket work yet).

Idempotency: installation upsert convergent on `(provider, installation_rid)`; delivery id not deduped.

## Response

- `200` — `{ "status": "accepted" }` (typical)
- `401` — bad/missing signature
- `400` — unparsable payload
- `500` — dispatch/enqueue failure on handled events

## Code index

- Route: `routes.go`
- Handler: `handlers/webhooks/github.go`, `handler.go`
- Push use case: `usecases/vcs/capabilities/webhooks/push/push_webhook_usecase.go`
- Installation: `usecases/vcs/capabilities/webhooks/installation/installation_webhook_usecase.go`
- Queue: `core/application/library/pushdispatch/pushdispatch.go`
- Bootstrap: `internal/bootstrap/bootstrap.go` (wires `NewWebhooksHandler`, `pushevent.NewUseCase(pushQ, …)`)
