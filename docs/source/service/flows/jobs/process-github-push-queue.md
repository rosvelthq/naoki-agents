# Worker: GitHub push dispatch queue

In-memory buffered channel between the GitHub webhook handler and a background goroutine. **Today the consumer is a stub** (structured log only); NAOKIFILE re-evaluation runs **synchronously** in `pushevent.Execute` before dispatch.

## Entry

`main.go` starts `workers.StartPushWorker(ctx, containerRuntime, GitHubPushInbox)` when webhooks are enabled and `GitHubPushInbox != nil`.

Not a `orc_jobs` kind — no Claim/Complete lifecycle.

## Enqueued by

| Source | When |
|--------|------|
| [receive-github-webhook.md](../vcs/webhooks/receive-github-webhook.md) | After `pushevent.Execute` validates push → `DispatchGitHubPush(ctx, cmd)` |

`pushevent.UseCase.Execute` order:

1. **NAOKIFILE path** (when `enqueue` + `installations` + `repos` wired): default-branch push on linked repo → `EnqueueEvaluation(repoID, headSHA)` — see [run-naokifile-evaluation.md](./run-naokifile-evaluation.md). Errors fail the webhook.
2. **Dispatch path** (when `GitHubPushQueue` wired): non-blocking send to channel. `ErrPushQueueFull` → webhook **500**. Either path may be nil (skipped silently).

When `dispatch == nil`, push is logged as no-op after enqueue attempt.

## Queue configuration

- Type: `GitHubPushQueue` — `chan pushevent.Command` with buffer size from `NAOKI_GITHUB_PUSH_QUEUE_SIZE` (default **64**, min 1).
- `Dispatch`: `select` on `ctx.Done()` or channel send; `default` branch → `ErrPushQueueFull`.
- Bootstrap: `NewGitHubPushQueue(cfg.GitHubPushQueueSize)` when webhooks enabled (`bootstrap.go` ~879).

## Worker behavior (current placeholder)

`StartPushWorker` loop until `ctx` cancelled:

1. Read `pushevent.Command` from inbox.
2. `handlePush(ctx, rt, cmd)` — logs `repo`, `ref`, `head`, `forced`, `deliveryID`.
3. `EnvironmentsProvider` parameter is **unused** (`_ = rt`).

No clone, no ticket updates, no job enqueue in the worker today.

## Command fields

From webhook → `pushevent.Command`: `RepoFullName`, `Ref`, `HeadSHA`, `Forced`, `DeliveryID`, `InstallationID`, `RepositoryRID` (GitHub numeric id for repo lookup in enqueue path).

## Failure modes

| Condition | Webhook / worker |
|-----------|----------------|
| Queue full | `ErrPushQueueFull` → **500** |
| `ctx` cancelled on dispatch | `ctx.Err()` returned |
| Worker stopped | Channel drained; goroutine exits on `ctx.Done()` |

NAOKIFILE rebuild on push is **not** delegated to this worker — it runs in `pushevent` before dispatch. Ticket pipeline is unaffected.

## Code index

| Area | Path |
|------|------|
| Queue + worker | `source/service/core/application/library/pushdispatch/pushdispatch.go` |
| Producer use case | `source/service/core/application/usecases/vcs/webhooks/push/use_case.go` |
| Bootstrap / env | `source/service/presentation/service/internal/bootstrap/bootstrap.go` (`GitHubPushQueueSize`, `githubPushQueueSizeFromEnv`) |
| Main | `source/service/presentation/service/main.go` |
