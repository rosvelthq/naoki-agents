# Job queue

Persistent background work uses `orc_jobs` and `orc_job_logs` (Orchestrator module, prefix `orc_`). Port: [`JobQueue`](../../../../source/service/core/ports/output/jobqueue.go). The queue itself is the [`jobmachine`](../../../../source/services/jobmachine/) service (see [Service](#service)): Postgres driver [`jobmachine/postgres`](../../../../source/services/jobmachine/postgres/), in-process driver (tests / `INTERNAL__JOBS__DRIVER=memory`) [`jobmachine/memory`](../../../../source/services/jobmachine/memory/). Naoki reaches it through the bridge adapter [`adapters/jobqueue/jobmachine`](../../../../source/service/adapters/jobqueue/jobmachine/).

Per-kind orchestration is documented under [flows/jobs/](../flows/jobs/). This page is the **queue contract** only.

## Service

The queue lives in `source/services/jobmachine` (module `naokiagents/services/jobmachine`), shaped like `services/ecosystem`: a contract, drivers, and a conformance suite.

```text
source/services/jobmachine/
  jobmachine.go, errors.go   the contract: Queue, Job, JobLog, Lease, Caps, Status, LogStatus, Kind
  postgres/                  Postgres driver (orc_jobs, orc_job_logs); WithConn joins a caller's transaction
  memory/                    in-process driver
  conformance/               the suite both drivers pass
```

**What the service owns (contract):** enqueue with idempotency, claim under a lease, capped claim per kind and `organization_id`, fenced `Complete` / `Fail` / `Snooze`, `Cancel`, lock-key mutual exclusion, lookup by keys, liveness touch, reclaim of stale `RUNNING` rows. It never reads a payload, never joins another table, and `Kind` is an opaque string.

**What belongs to Naoki (not the service):** the kinds (`core/domain/job`: `TICKETS_EXECUTION`, ...), their payloads, and the key vocabulary the enqueuers declare (`ticket:<id>`, `project:<id>`, `repo:<id>`, see [Keys](#keys)). `core/domain/job` keeps that vocabulary; the bridge `adapters/jobqueue/jobmachine` implements `output.JobQueue` over a `jobmachine.Queue`, translating the types field by field and the service's `ErrNoJob` / `ErrLeaseLost` to the port's (it matches both with `errors.Is`). The host (`wire/jobqueue.go`) builds the driver and wraps it.

Driver-specific behavior (SQL, indexes, claims that join a caller's transaction) is tested in the driver's package; everything expressible through the interface is in `conformance`.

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
| **Lock key** (`lock_key`, optional) | Two jobs *running* at once on the same resource | Unique partial index `orc_jobs_one_running_per_lock_key_idx` over `lock_key WHERE status = 'RUNNING' AND lock_key IS NOT NULL`. |

The lock key is mutual exclusion enforced by the database, not a check. A claim skips a `QUEUED` row while another `RUNNING` row holds the same key, but two concurrent claims can still pick different rows with one key before either sees the other's uncommitted `RUNNING` row. The unique index rejects the second one (`23505`), and the claim reports it as [`ErrNoJob`](../../../../source/service/core/ports/output/jobqueue.go) so that worker sleeps and retries.

Enqueue shapes (keys, payloads) are owned by each use case — see [flows/jobs/run-ticket-evaluation.md](../flows/jobs/run-ticket-evaluation.md) and [flows/jobs/run-naokifile-evaluation.md](../flows/jobs/run-naokifile-evaluation.md).

## Organization

`orc_jobs.organization_id` is set at enqueue time (every kind except `SEND_EMAIL` requires it; [`jobdispatch`](../../../../source/service/core/application/services/jobdispatch/svc_enqueue.go) fills it from the request or the context). The queue reads it directly, with no join: per-organization caps count `RUNNING` rows by this column, and a row without an organization counts together with the other rows without one.

## Keys

`orc_jobs.keys` (`text[]`, default `'{}'`, GIN index `orc_jobs_keys_gin_idx`) are the handles an enqueuer declares for a job: `ticket:<id>`, `project:<id>`, `repo:<id>` (constructors in [`core/domain/job/keys.go`](../../../../source/service/core/domain/job/keys.go)). The queue treats them as opaque strings and **never reads the payload** nor joins to Naoki tables to find a job.

- A request declares its keys by implementing `JobEnqueueKeys` (`Keys() []string`); `jobdispatch` copies them onto the job. A request lists **every** ticket, project and repository it carries; a kind that carries none (`BILLING_SEAT_SYNC`, `SEND_EMAIL`, `SUPABASE_BRANCH_PROVISION`) does not implement it.
- `ListByKeys(ctx, keys, activeOnly)` returns the jobs whose keys overlap `keys` (`keys && $1::text[]`), newest first; with `activeOnly` only `QUEUED` and `RUNNING` ones. No keys returns nothing.
- Callers: cancelling a ticket's open jobs when its agent is cleared (`ticket:<id>`), and the project's active jobs (`project:<id>` plus the `repo:<id>` of each repository linked to the project, which the use case resolves through the VCS links port, not the queue).

Migration `20261006010000_orc_jobs_keys.sql` adds the column and index and backfills only open rows (`QUEUED`, `RUNNING`) from the payload fields the enqueuers used before (`ticket_id`, `tickets`, `project_id`, `repository_id`); closed rows keep `{}`. It drops `idx_orc_jobs_payload_tickets`, which only the old ticket lookup used. Rows inserted outside the dispatcher (the `jobsgen` and `seed` scripts) write `keys` in the same format.

## Claim

`Claim(ctx, workerID, kinds)`:

1. Picks the highest `priority`, then oldest `created_at`, among `QUEUED` rows with `claimable_at <= now()` and valid `expires_at`.
2. Optional `kinds` filter — each worker pool goroutine group passes its handler's kind only.
3. **`FOR UPDATE SKIP LOCKED`** — concurrent workers do not block each other on different rows.
4. Skips rows whose `lock_key` is held by a `RUNNING` row (see above).
5. In **one statement** (CTE): promotes the row to `RUNNING`, gives it a new lease (`lease_id`), sets `last_activity_at = now()` and inserts the lease's `RUNNING` log row (`locked_by`, `locked_key`, `attempt`). A claim never exists without its log.

Returns [`ErrNoJob`](../../../../source/service/core/ports/output/jobqueue.go) when nothing is claimable (workers sleep and retry).

## Leases and fencing

A claim is a **lease**: `orc_jobs.lease_id` is the id of the claim's `RUNNING` `orc_job_logs` row, set when the row is claimed. [`Claim`](../../../../source/services/jobmachine/postgres/claim.go) returns it in the log; `job.JobLog.Lease()` builds the `job.Lease{JobID, ID}` that the closing writes carry.

`Complete`, `Fail` and `Snooze` take the lease and write only while the row is still `RUNNING` **under that lease**; they close **that** lease's log (`orc_job_logs.id = lease`), not "the `RUNNING` log of the job". The job and its log are updated in one statement ([`lease.go`](../../../../source/services/jobmachine/postgres/lease.go)). When the row is no longer held by the lease — a later claim took it, it was cancelled, or it was reclaimed — nothing is written and the call returns [`ErrLeaseLost`](../../../../source/service/core/ports/output/jobqueue.go). The worker pool logs it at Info; it is not a job failure. This is what keeps a worker that was reclaimed (or lost a race with a cancel) from closing the next attempt of the same job, or its log.

A row claimed before leases existed has a `NULL` `lease_id`; it is closed with an empty lease and its log is found by job. Migration `20261006000000_orc_jobs_leases.sql` gives rows already `RUNNING` the lease of their newest `RUNNING` log.

`Cancel` is not fenced: it takes any non-terminal job and marks the `RUNNING` log `CANCELLED`; the worker's own closing write then gets `ErrLeaseLost`.

## Execution concurrency (`TICKETS_EXECUTION`)

Execution workers use [`ClaimCapped`](../../../../source/services/jobmachine/postgres/claim_capped.go) instead of generic `Claim`. Caps are enforced at claim time — enqueue and idempotency (`ticket:{id}:tickets_execution`) are unchanged. `ClaimCapped(ctx, workerID, kind, caps)` is neutral: it knows a kind and two numbers, nothing about tickets.

| Env var | Role |
|---------|------|
| `PRESENTATION__WORKERS__EXECUTION__WORKERS` | Max `RUNNING` execution jobs instance-wide; also the execution worker goroutine count (`caps.Total`). |
| `PRESENTATION__WORKERS__EXECUTION__PER_ORGANIZATION_WORKERS` | Max `RUNNING` execution jobs per organization (`caps.PerOrganization`). Clamped to `WORKERS` at boot when greater. |

Among claimable jobs within both caps, higher priority wins. Older creation times break ties. When an org or the instance is at cap, candidate rows are **skipped** (remain `QUEUED`) rather than claimed.

**The caps hold across concurrent claimers.** Counts are `RUNNING` rows of the kind, overall and by `orc_jobs.organization_id`. Capped claims of one kind are serialized: a transaction first takes an advisory lock on the kind (`pg_advisory_xact_lock`), and the claim statement that follows reads a snapshot taken after any earlier capped claim committed (Read Committed gives each statement its own snapshot, which is why the lock is its own statement). Without the lock the counts would race and `RUNNING` could exceed the caps.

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
| **Complete** (lease) | Handler finished (success or tool-class failure) | → `FINISHED` | → `SUCCEEDED`, `FAILED`, etc. |
| **Fail** (lease) | Crash-class error from handler | → `QUEUED` (retry) or `FINISHED` (exhausted); `attempt++` | → `FAILED` |
| **Snooze** (lease) | Prerequisites not met yet ([`IsHandleable`](../../../../source/service/core/application/interfaces/worker_handler.go)) | → `QUEUED` at `claimable_at` | → `SNOOZED`; **no** attempt bump |
| **Cancel** | External cancel | → `FINISHED` | → `CANCELLED` |

The first three are fenced by the lease and return `ErrLeaseLost` when it no longer holds the job.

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

If a process dies mid-handler without `Complete` / `Fail`, the job stays `RUNNING` and holds the lock key. `ReclaimStaleRunning` requeues rows whose `last_activity_at` stopped, failing each one under the lease it was read with (so a job whose worker closes it meanwhile is left alone); it currently runs only at startup. Other recovery is operational (reaper, manual fix) — not the worker pool's job on shutdown. See [workers.md](./workers.md#stuck-rows-on-shutdown).

## Code index

| Piece | Path |
|-------|------|
| Port | `core/ports/output/jobqueue.go` |
| Service contract | `services/jobmachine/{jobmachine,errors}.go` |
| Bridge (port over the service) | `adapters/jobqueue/jobmachine/bridge.go` |
| Enqueue / Claim / Complete / Fail / Snooze | `services/jobmachine/postgres/*.go` |
| Claim, lease fencing | `services/jobmachine/postgres/{claim,lease}.go` |
| Capped claim (kind + org caps) | `services/jobmachine/postgres/claim_capped.go` |
| Lookup by keys | `services/jobmachine/postgres/list_by_keys.go`, `core/domain/job/keys.go` |
| Memory driver | `services/jobmachine/memory/queue.go` |
| Conformance suite | `services/jobmachine/conformance/` |
| Pool | `adapters/workers/pool.go` |
| Migrations | `supabase/migrations/20260509055816_create_orchestrator_tables.sql`, `20261006000000_orc_jobs_leases.sql`, `20261006010000_orc_jobs_keys.sql` |
