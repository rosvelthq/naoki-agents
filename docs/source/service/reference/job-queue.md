# Job queue

Persistent background work uses `orc_jobs` and `orc_job_logs` (Orchestrator module, prefix `orc_`). Port: [`JobQueue`](../../../../source/service/core/ports/output/jobqueue.go). Production adapter: [`adapters/jobqueue/postgresql`](../../../../source/service/adapters/jobqueue/postgresql/). In-process adapter (tests / `INTERNAL__JOBS__DRIVER=memory`): [`adapters/jobqueue/memory`](../../../../source/service/adapters/jobqueue/memory/).

Per-kind orchestration is documented under [flows/jobs/](../flows/jobs/). This page is the **queue contract** only.

## Row lifecycle (`orc_jobs`)

```text
QUEUED → RUNNING → FINISHED
         ↓
       QUEUED   (retry after crash-class Fail, or Snooze)
```

- **Terminal:** `FINISHED` only. Success and failure are recorded on **`orc_job_logs`**, not as separate job-row statuses.
- **`attempt`** starts at `1` on insert; **`Fail`** increments it. When `attempt >= max_attempts` after a fail, the row becomes `FINISHED` (exhausted).
- **`claimable_at`** — earliest time a `QUEUED` row may be claimed (backoff after `Fail` or `Snooze`).
- **`expires_at`** — optional; expired rows are not claimable.

## Idempotency vs lock key

| Mechanism | Prevents | Scope |
|-----------|----------|--------|
| **Idempotency** (`idempotency` column, required) | Duplicate *active* work for the same logical trigger | Unique among rows with `status IN ('QUEUED','RUNNING')`. `Enqueue` on conflict returns the existing row. |
| **Lock key** (`lock_key`, optional) | Two jobs *running* at once on the same resource | Claim skips a row when another `orc_job_logs` row is `RUNNING` with the same `locked_key`. |

Enqueue shapes (keys, payloads) are owned by each use case — see [flows/jobs/run-ticket-evaluation.md](../flows/jobs/run-ticket-evaluation.md) and [flows/jobs/run-naokifile-evaluation.md](../flows/jobs/run-naokifile-evaluation.md).

## Claim

`Claim(ctx, workerID, kinds)`:

1. Picks the highest `priority`, then oldest `created_at`, among `QUEUED` rows with `claimable_at <= now()` and valid `expires_at`.
2. Optional `kinds` filter — each worker pool goroutine group passes its handler's kind only.
3. **`FOR UPDATE SKIP LOCKED`** — concurrent workers do not block each other on different rows.
4. Lock-key check against `orc_job_logs` where `status = 'RUNNING'`.
5. Promotes the row to `RUNNING`, sets `last_activity_at = now()`, and inserts a `RUNNING` log row (`locked_by`, `locked_key`, `attempt`).

Returns [`ErrNoJob`](../../../../source/service/core/ports/output/jobqueue.go) when nothing is claimable (workers sleep and retry).

## Execution concurrency (`TICKETS_EXECUTION`)

Execution workers use [`ExecutionJobClaimer.ClaimExecution`](../../../../source/service/core/ports/output/jobqueue.go) instead of generic `Claim`. Caps are enforced at claim time — enqueue and idempotency (`ticket:{id}:tickets_execution`) are unchanged.

| Env var | Role |
|---------|------|
| `WORKERS__EXECUTION__TOTAL_COUNT` | Max `RUNNING` execution jobs instance-wide; also the execution worker goroutine count. |
| `WORKERS__EXECUTION__PER_ORGANIZATION_COUNT` | Max `RUNNING` execution jobs per organization. Clamped to `TOTAL_COUNT` at boot when greater. |

Scheduling is **FCFS** among claimable rows that pass both caps. When an org or the instance is at cap, candidate rows are **skipped** (remain `QUEUED`) rather than claimed.

**Cap enforcement is best-effort.** Counts are checked in the claim query without serializing all concurrent claimers. Under parallel workers or multiple API replicas, `RUNNING` can briefly exceed the configured caps (typically by at most the number of simultaneous claim attempts). Stricter guarantees require a follow-up (advisory locks, `SERIALIZABLE`, or post-lock revalidation).

Organization is resolved at claim time via SQL join — `orc_jobs` has no `organization_id` column:

```text
payload.ticket_id (or legacy payload.tickets[0])
  → tkt_tickets → tkt_trackers → prj_projects.organization_id
```

Rows with invalid or missing ticket references are not claimable (payload ticket id is matched as text against `tkt_tickets.id` — malformed values are skipped without failing the claim query).

## Worker liveness (`last_activity_at`)

Column on `orc_jobs` (`20260509055816_create_orchestrator_tables.sql`):

- Set on **Claim** and refreshed by **`TouchActivityBatch`** while the job is `RUNNING`.
- Workers accumulate job IDs in memory; `workeractivity` flushes them in bulk every **30s** (and once on shutdown).
- Container reaper uses `last_activity_at` for stale-age decisions — works across load-balanced API replicas.

| Method | When |
|--------|------|
| **GetByIDs** | Container reaper batch lookup per sweep |
| **TouchActivityBatch** | Periodic flush from `workeractivity`; empty slice is no-op |

## Complete, Fail, Snooze, Cancel

| Method | When | Job row | Log row |
|--------|------|---------|---------|
| **Complete** | Handler finished (success or tool-class failure) | → `FINISHED` | → `SUCCEEDED`, `FAILED`, etc. |
| **Fail** | Crash-class error from handler | → `QUEUED` (retry) or `FINISHED` (exhausted); `attempt++` | → `FAILED` |
| **Snooze** | Prerequisites not met yet ([`IsHandleable`](../../../../source/service/adapters/workers/handler.go)) | → `QUEUED` at `claimable_at` | → `SNOOZED`; **no** attempt bump |
| **Cancel** | External cancel | → `FINISHED` | → `CANCELLED` |

Worker pool mapping: [workers.md](./workers.md), [error-handling.md](./error-handling.md).

## Job kinds

Defined in [`core/domain/job/kind.go`](../../../../source/service/core/domain/job/kind.go):

| Kind | Typical flow doc |
|------|------------------|
| `TICKETS_EVALUATION` | [run-ticket-evaluation](../flows/jobs/run-ticket-evaluation.md) |
| `DECOMPOSITION` | [run-ticket-decomposition](../flows/jobs/run-ticket-decomposition.md) |
| `TICKETS_EXECUTION` | [run-ticket-execution](../flows/jobs/run-ticket-execution.md) |
| `CODE_REVIEW` | [run-code-review](../flows/jobs/run-code-review.md) |
| `NAOKIFILE_EVALUATION` | [run-naokifile-evaluation](../flows/jobs/run-naokifile-evaluation.md) |
| `REPOSITORY_INITIALIZATION` | [create-repository-from-template](../flows/vcs/repositories/create-repository-from-template.md) |
| `SEND_EMAIL` | [send-invite-email](../flows/jobs/send-invite-email.md) |
| `BILLING_SEAT_SYNC` | [sync-billing-seats](../flows/jobs/sync-billing-seats.md) |
| `GIT_SYNC_BASE` | [run-git-sync-base](../flows/jobs/run-git-sync-base.md) |
| `OUTBOUND_CHECK` | [run-outbound-check](../flows/jobs/run-outbound-check.md) |

## Stuck `RUNNING` rows

If a process dies mid-handler without `Complete` / `Fail`, the job stays `RUNNING` and holds the lock key. Recovery is operational (reaper, manual fix, or future sweeper) — not the worker pool's job on shutdown. See [workers.md](./workers.md#stuck-rows-on-shutdown).

## Code index

| Piece | Path |
|-------|------|
| Port | `core/ports/output/jobqueue.go` |
| Enqueue / Claim / Complete / Fail / Snooze | `adapters/jobqueue/postgresql/*.go` |
| Execution claim (org + global caps) | `adapters/jobqueue/postgresql/claim_execution.go` |
| Pool | `adapters/workers/pool.go` |
| Migration | `supabase/migrations/20260509055816_create_orchestrator_tables.sql` |
