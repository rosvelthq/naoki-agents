# Workers

Job-queue **driving adapter** in `adapters/workers/`. Workers translate a claimed `orc_jobs` row into use-case calls — no business logic here.

Queue contract: [job-queue.md](./job-queue.md). Per-kind traces: [flows/jobs/](../flows/jobs/).

## Layout

```text
adapters/workers/
├── pool.go, handler.go
├── evaluation/              TICKETS_EVALUATION (+ reaper)
├── decomposition/           DECOMPOSITION
├── execution/               TICKETS_EXECUTION
├── codereview/              CODE_REVIEW
├── naokifileevaluation/     NAOKIFILE_EVALUATION
├── repositoryinitialization/ REPOSITORY_INITIALIZATION
├── emailsender/             SEND_EMAIL
├── billingseatsync/         BILLING_SEAT_SYNC
└── gitsyncbase/             GIT_SYNC_BASE
```

Registration and goroutine counts: `presentation/service/internal/bootstrap/bootstrap.go` (gated on env and prerequisites).

## Pool

One goroutine group per registered `job.Kind`. Each group calls `JobQueue.Claim` filtered to that kind so a slow backlog cannot starve fast kinds. **`TICKETS_EXECUTION`** uses [`ClaimExecution`](../../../../source/service/core/ports/output/jobqueue.go) with per-org and instance-wide RUNNING caps (see [job-queue.md](./job-queue.md#execution-concurrency-tickets_execution)).

| Setting | Default |
|---------|---------|
| `WorkerID` | `naoki-worker` (suffixed `-<kind>-<n>` per goroutine) |
| `IdleBackoff` | 2s after `ErrNoJob` |
| `ErrorBackoff` | 5s after claim errors |

### Execution worker env

| Variable | Default | Notes |
|----------|---------|-------|
| `WORKERS__EXECUTION__TOTAL_COUNT` | `1` | Goroutine count and global `RUNNING` cap for `TICKETS_EXECUTION`. |
| `WORKERS__EXECUTION__PER_ORGANIZATION_COUNT` | `1` | Per-org `RUNNING` cap; clamped to `TOTAL_COUNT` at boot. |

Replaces the removed `NAOKI_EXECUTION_WORKERS`. Full list: [configuration.md](../presentation/service/configuration.md).

## Handler contract

```go
type Handler interface {
    Kind() job.Kind
    Handle(ctx context.Context, j job.Job) (HandlerResult, error)
}

type HandlerResult struct {
    Status job.LogStatus  // SUCCEEDED, FAILED, …
    Note   string
}
```

| Handler return | Pool action |
|----------------|-------------|
| `(result, nil)` | `Complete` → job `FINISHED`, log `result.Status` |
| `err` crash-class | `Fail` → retry or exhausted (see [error-handling.md](./error-handling.md)) |
| `err` tool-class | `Complete(FAILED, …)` — terminal, no retry |
| `context.Canceled` | No write (row already cancelled) |

Optional [`IsHandleable`](../../../../source/service/adapters/workers/handler.go): snooze or mark unworkable before `Handle` when dependencies are missing.

## Handler registry

| `job.Kind` | Package | Orchestrates | Flow doc |
|------------|---------|--------------|----------|
| `TICKETS_EVALUATION` | `evaluation/` | `tickets/capabilities/ticketsevaluation/{process,apply}` | [run-ticket-evaluation](../flows/jobs/run-ticket-evaluation.md) |
| `DECOMPOSITION` | `decomposition/` | `tickets/capabilities/decomposition/{process,apply}` | [run-ticket-decomposition](../flows/jobs/run-ticket-decomposition.md) |
| `TICKETS_EXECUTION` | `execution/` | `tickets/capabilities/ticketsexecution/{process,apply,publish}` | [run-ticket-execution](../flows/jobs/run-ticket-execution.md) |
| `CODE_REVIEW` | `codereview/` | `tickets/capabilities/codereview/{process,apply,publish}` | [run-code-review](../flows/jobs/run-code-review.md) |
| `NAOKIFILE_EVALUATION` | `naokifileevaluation/` | evaluate + build + smoke; Hatsu `set_naokifile` fallback | [run-naokifile-evaluation](../flows/jobs/run-naokifile-evaluation.md) |
| `REPOSITORY_INITIALIZATION` | `repositoryinitialization/` | template scaffold + push | [create-repository-from-template](../flows/vcs/repositories/create-repository-from-template.md) |
| `SEND_EMAIL` | `emailsender/` | SMTP send for org invites | [send-invite-email](../flows/jobs/send-invite-email.md) |
| `BILLING_SEAT_SYNC` | `billingseatsync/` | Stripe seat quantity after membership change | [sync-billing-seats](../flows/jobs/sync-billing-seats.md) |
| `GIT_SYNC_BASE` | `gitsyncbase/` | `tickets/capabilities/gitsync/process` (boot → merge → close) | [run-git-sync-base](../flows/jobs/run-git-sync-base.md) |

Kinds without a registered handler are never claimed. Wiring is skipped when prerequisites are missing (e.g. no container runtime → evaluation disabled; API still runs).

## Evaluation handler notes

`evaluation/handler.go`: **process** errors may retry (crash-class); **apply** errors are terminal (no queue retry).

## NAOKIFILE evaluation

Fast path: resolve committed blob or virtual draft → parse v2 NAOKIFILE → build
image → optional smoke. On repairable failure, a **Hatsu agent loop** explores
the repo and calls **`set_naokifile`** until the full pipeline passes or
`DefaultMaxSetFailures` (10) is exhausted. Tool-class errors stay in the loop;
crash-class bubbles to the pool. See [run-naokifile-evaluation](../flows/jobs/run-naokifile-evaluation.md).

## Stuck rows on shutdown

Mid-`Handle` death without a terminal write leaves `RUNNING` and holds the lock key. Recovery is operational — not the pool's responsibility on shutdown. After a clean `Handle` return, the pool still attempts a best-effort terminal write even if `ctx` is cancelling.

## Adding a handler

1. Add `Kind` in `core/domain/job/kind.go`.
2. Implement `workers.Handler`.
3. `pool.Register` in bootstrap with an appropriate goroutine count.
4. Add a flow doc under `flows/jobs/` if orchestration is non-trivial.
