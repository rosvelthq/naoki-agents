# Job Queue Port

## Overview

The job queue port manages the lifecycle of work items — issues that need to be processed through the pipeline. It decouples the worker from any specific queuing mechanism by defining a contract for enqueuing, dequeuing, and transitioning jobs through their states. Implementations must be safe to use concurrently and must support retry and stale-job recovery so that no work is silently lost if a worker crashes or restarts.

## Responsibilities

- Accept new jobs and persist them in a durable pending state.
- Serve the next available job to a worker, marking it as in-progress atomically.
- Record the outcome of a job (completed, failed, or returned for retry).
- Track attempt counts so retry limits can be enforced.
- Detect jobs that have been in-progress beyond a timeout threshold and re-queue them.

## Job Lifecycle

### States

| State | Meaning |
|---|---|
| `pending` | Waiting to be picked up by a worker. |
| `in_progress` | Currently being processed by a worker. |
| `completed` | Pipeline finished successfully. Terminal. |
| `failed` | Exhausted retry attempts or encountered a permanent error. Terminal. |
| `returned` | Returned to pending for another attempt (retry). |

### Transitions

```
pending ──► in_progress ──► completed
                │
                ├──► returned ──► pending
                │
                └──► failed
```

| Transition | Trigger |
|---|---|
| `pending → in_progress` | Worker dequeues the job. |
| `in_progress → completed` | Worker reports successful pipeline run. |
| `in_progress → returned` | Worker reports a retriable error and attempt limit not yet reached. |
| `returned → pending` | Implicit — the job re-enters the pending pool immediately. |
| `in_progress → failed` | Worker reports a permanent error, or attempt limit exceeded. |
| `in_progress → pending` | Stale recovery — a timed-out in-progress job is re-queued by the recovery mechanism. |

## Contract Requirements

### Enqueue

- Accepts an issue identifier and project identifier.
- Creates a new job in `pending` state with attempt number initialised to zero.
- Must be idempotent with respect to duplicate submissions: enqueueing the same issue for the same project while a job for it is already active (pending or in-progress) must not create a duplicate. Whether a second enqueue is silently ignored or returns a distinct error is implementation-defined, but must not corrupt queue state.

### Dequeue

- Returns exactly one job, transitioning it atomically from `pending` to `in_progress`.
- If no jobs are pending, returns a sentinel (nil/not-found), not an error.
- The transition must be atomic: two concurrent workers must never receive the same job.
- Records the time the job was dequeued so stale detection has a reference point.

### Status Update

- Accepts a job identifier and a target terminal or intermediate state (`completed`, `failed`, `returned`).
- For `returned`, increments the attempt counter and resets the job to `pending`.
- Must be idempotent: applying the same terminal state to a job that is already in that terminal state must not error.

### Retry

- The attempt counter is incremented each time a job transitions through `returned → pending`.
- The caller (worker) is responsible for deciding whether the attempt limit has been reached before calling the status update; the queue port records the count faithfully.
- The maximum number of attempts is a concern of the worker, not the queue.

### Stale Job Recovery

- The port must expose a recovery operation that finds all jobs in `in_progress` state whose dequeue timestamp is older than a configurable threshold.
- Each discovered stale job must be transitioned back to `pending` and its attempt counter incremented, as if it had been explicitly returned.
- Recovery must be safe to invoke repeatedly and concurrently; double-recovery of the same job must produce the same result as a single recovery.
- The worker calls this on startup and may call it on a periodic schedule.

## Adapter Guidelines

- **Atomicity.** The dequeue transition (pending → in_progress) must use a single atomic operation (e.g., a `UPDATE … WHERE status = 'pending' LIMIT 1 RETURNING …` in SQL) to prevent double-dispatch.
- **Durability.** Jobs must survive process restarts. In-memory implementations are only appropriate for testing.
- **Indexing.** Adapters should index on `(status, created_at)` so dequeue and stale-recovery queries remain efficient as the queue grows.
- **Clock source.** Use a wall-clock timestamp supplied by the caller or the storage layer consistently; avoid mixing sources, as this makes stale detection unreliable.
- **No polling inside the adapter.** The port does not own the polling loop. The worker calls dequeue on its own schedule; the adapter simply services the call.
- **Error semantics.** Distinguish between "no job available" (not an error) and storage-layer failures (error). Callers handle these cases differently.
