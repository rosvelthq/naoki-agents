# Flow: job queue

How the PostgreSQL-backed job queue behaves. This is the plumbing behind every background operation (today: evaluation; soon: execution, decomposition, code review).

Read this with [data-model.md](../data-model.md) open at the `jobs` table.

## Core contract

`core/ports/output/jobqueue.go` defines five operations:

```go
Enqueue(ctx, job)              // insert, idempotent on idempotency_key
Claim(ctx, workerID, kinds)    // atomically move QUEUED → RUNNING, respects lock_key
Complete(ctx, jobID, status, note)  // terminal write (SUCCEEDED|FAILED|CANCELLED)
Fail(ctx, jobID, err)          // crash handling + conditional re-enqueue
Cancel(ctx, jobID)             // any non-terminal → CANCELLED
ListByTicketID(ctx, ticketID)  // read-model for UI/API
```

Status machine:

```
  Enqueue
     │
     ▼
  QUEUED  ──────────Claim─────────►  RUNNING
     ▲                                  │
     │                                  ├──Complete──►  SUCCEEDED
     │                                  │
     │                                  ├──Complete──►  FAILED
     │                                  │
     │                                  ├──Cancel──►    CANCELLED
     │                                  │
     └─── Fail (with attempts left) ────┘
```

## Idempotency key

**Purpose:** prevent duplicate non-terminal jobs for the same trigger.

**Uniqueness:** partial-unique index `idx_jobs_idempotency_active` on `idempotency_key WHERE status IN ('QUEUED','RUNNING')`.

**Released when:** the job reaches a terminal status. At that moment the same key can be enqueued again.

**Chosen by:** the enqueuing use case. For evaluation it is `"ticket:<id>:<attempt>"`, which means a ticket can be re-evaluated later but two evaluations cannot run side by side for the same attempt.

**Enqueue on conflict:** `INSERT ... ON CONFLICT DO NOTHING RETURNING ...`. If there is already an active job with the same key, the existing job is returned and no duplicate is created.

## Lock key

**Purpose:** prevent two jobs from **running** at once, even if both are queued and ready.

**Uniqueness:** partial-unique index `idx_jobs_running_lock_key` on `lock_key WHERE status='RUNNING' AND lock_key IS NOT NULL`.

**Released when:** the job leaves `RUNNING` (any terminal status).

**Typical values:** `"project:<id>"`, `"ticket:<id>"`.

**Null lock key:** fully parallel, no serialization.

## Claim SQL

The single interesting query. Atomically picks the next claimable job while respecting lock-key mutual exclusion.

```sql
UPDATE jobs
SET status = 'RUNNING',
    attempt = attempt + 1,
    started_at = COALESCE(started_at, now()),
    updated_at = now()
WHERE id = (
  SELECT q.id FROM jobs q
  WHERE q.status = 'QUEUED'
    AND q.kind = ANY($kinds)
    AND (q.lock_key IS NULL OR NOT EXISTS (
      SELECT 1 FROM jobs r
      WHERE r.status = 'RUNNING' AND r.lock_key = q.lock_key
    ))
  ORDER BY q.priority DESC, q.created_at ASC
  FOR UPDATE SKIP LOCKED
  LIMIT 1
)
RETURNING *;
```

Key pieces:

- `ORDER BY priority DESC, created_at ASC` — highest priority first, FIFO within a priority.
- `FOR UPDATE SKIP LOCKED` — many workers can claim concurrently without contention; a row another worker already selected is skipped.
- `NOT EXISTS (... r.status='RUNNING' AND r.lock_key=q.lock_key)` — the mutual-exclusion guard. Two jobs with the same non-null lock key can both be `QUEUED`, but only one can be `RUNNING`.
- Returns zero rows → `ErrNoJob` → the worker pool backs off and polls again.

## Retries

The worker pool decides whether a failure retries based on how the error is classified by `shared/retry/classify.go`:

- **Crash-class errors** (timeout, unreachable dependency, transient DB error, process killed): `JobQueue.Fail`. If `attempt < max_attempts`, the row goes back to `QUEUED` with `started_at = NULL` so it can be claimed again. If it is already at `max_attempts`, the row goes to `FAILED` with the error in `note`.
- **Non-crash errors** (domain errors, validation, auth, apply-phase errors that would duplicate state on retry): `JobQueue.Complete(FAILED, note=err)`. No retry.

Default `max_attempts = 3`. Each successful `Claim` increments `attempt`.

## Stuck `RUNNING` rows

If a worker dies without calling `Complete` or `Fail`, the row stays `RUNNING` and its lock key is held. Recovery mechanisms:

- On startup, the worker pool scans for its own worker id's `RUNNING` rows and flips them back (typical pattern; see `adapters/workers/pool.go` for the current implementation).
- A time-based sweep reclaims rows stuck `RUNNING` longer than a configured threshold.

This is the one place where the queue is not purely at-least-once-on-its-own: you need a restart sweep or reaper to be correct after crashes.

## Reading jobs

`JobQueue.ListByTicketID(ctx, ticketID)` backs `GET /v1/jobs?ticket_id=<id>`. It uses the GIN index `idx_jobs_payload_tickets` on `payload -> 'tickets'`, so the lookup is cheap even when the payload is large or the jobs table grows.

Ordering is newest first.

## When to give a job a lock key

Use a lock key when you want work to serialize. Rules of thumb:

- Multiple evaluations for the same project should not clone into the same workspace dir and hammer the GitHub token in parallel → `"project:<id>"`.
- Multiple jobs for the same ticket should not race to write the same rows → `"ticket:<id>"`.
- Independent reads, pure webhooks → leave lock key null and let them parallelize.

## Priority

`priority` is an integer, default 0. Higher wins. We do not currently vary it (all evaluation jobs are priority 0), but the claim query sorts by it so you can raise priority for urgent tickets without changing any code.
