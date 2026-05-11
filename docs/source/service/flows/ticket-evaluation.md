# Flow: ticket evaluation

The end-to-end path from "a user moves a ticket to TODO" to "a `ticket_evaluations` row exists with a verdict, complexity, and confidence". This is the flagship flow of the service; every layer shows up.

## The trigger

```
POST /v1/tickets/{ticketId}/transition
Content-Type: application/json
X-Organization-Id: <org>

{"status": "TODO"}
```

Any transition could be the trigger — what matters for evaluation is that the **new** status is `TODO` and the ticket is "workable for Naoki" (see [business-rules.md](../business-rules.md)).

## The path, step by step

### 1. HTTP handler
`adapters/httpapi/platform/handlers/tickets/transition_ticket.go`

- `authMw` validates the JWT and puts the account in the request context.
- `orgMw` reads `X-Organization-Id`, checks membership.
- Handler decodes the body and calls `transitionticket.UseCase.Execute(ctx, cmd)`.

### 2. Transition use case
`core/application/usecases/tickets/transition/use_case.go`

Inside a **single transaction** via `TxManager`:
1. Loads the ticket.
2. Calls `TransitionService.TransitionWithCascade(ctx, ticket, TODO)`. This enforces the status machine, writes the ticket, walks the cascade (see [business-rules.md](../business-rules.md)), and emits events.
3. If the new status is `TODO`, calls `enqueue.UseCase.Execute(ctx, EnqueueCommand{TicketID: id})`.

The whole thing commits or rolls back together.

### 3. Enqueue use case
`core/application/usecases/orchestrator/enqueue/use_case.go`

1. Loads the ticket's project.
2. Checks "workable for Naoki":
   - `ticket.assigned_agent_id == naokiAgentID`, and
   - at least one row in `vcs_repository_links` for the project.
   If either is false: returns `Response{Enqueued: false}`. The transition still commits.
3. Builds the payload: `{"tickets": ["<ticket-id>"], ...}`.
4. Builds the idempotency key: `"ticket:<id>:<attempt>"`.
5. Builds the lock key: typically `"project:<project-id>"` so evaluations for the same project serialize.
6. Calls `JobQueue.Enqueue(ctx, job)`.

### 4. Job queue insert
`adapters/jobqueue/postgresql/enqueue.go`

`INSERT ... ON CONFLICT (idempotency_key) WHERE status IN ('QUEUED','RUNNING') DO NOTHING RETURNING *`.

If a non-terminal job with the same idempotency key already exists, the insert is a no-op and the existing job is returned. This is what makes enqueue safe to call twice.

---

At this point the HTTP response is sent. The ticket is in `TODO`. A `QUEUED` job exists.

---

### 5. Worker claim
`adapters/workers/pool.go`

A pool goroutine loops:

1. Calls `JobQueue.Claim(ctx, workerID, []job.Kind{KindEvaluation})`.
2. The SQL claim atomically moves the oldest `QUEUED` job whose lock key is not taken into `RUNNING`:

```sql
UPDATE jobs SET status='RUNNING', attempt=attempt+1, started_at=now(), ...
WHERE id = (
  SELECT id FROM jobs q
  WHERE status='QUEUED' AND kind = ANY($kinds)
    AND (q.lock_key IS NULL OR NOT EXISTS (
      SELECT 1 FROM jobs r WHERE r.status='RUNNING' AND r.lock_key = q.lock_key
    ))
  ORDER BY priority DESC, created_at ASC
  FOR UPDATE SKIP LOCKED
  LIMIT 1
) RETURNING *
```

3. Dispatches to the handler registered for `KindEvaluation`.

### 6. Evaluation handler
`adapters/workers/evaluation/handler.go`

The handler orchestrates three use cases in order:

**6a. `process`** — `core/application/usecases/tickets/evaluation/process/`
- Decodes `payload.tickets`.
- For each repository link on the project:
  - On the host, `GitWorkspace.Clone` clones the repo shallow, using a short-lived installation token.
  - `ContainerRuntime.Run` starts a container with the cloned tree bind-mounted read-only at `/workspace` and the configured evaluation image.
  - The container runs an exploration script (list files, grep, etc.), stdout captured.
  - `LLMClient.Call` sends the ticket + exploration output; gets back a `{verdict, complexity, confidence, summary, reasoning}`.
  - The container and workspace are torn down unconditionally in `defer`.
- Returns a `ProcessResult` with per-repo evaluations.

**6b. `apply`** — `core/application/usecases/tickets/evaluation/apply/`
- Inside a transaction:
  - Updates `tickets.confidence` and `tickets.complexity` from the latest evaluation.
  - Inserts a new `ticket_evaluations` row with `source='evaluation'`, `source_ref=jobID`.

**6c. `publish`** — `core/application/usecases/tickets/evaluation/publish/`
- Formats the evaluation into a human-readable comment.
- Posts it to the relevant external channel (currently a stub; future: GitHub issue comment). Guarded against duplicates so a retry doesn't double-post.

### 7. Terminal write
Back in the pool (`adapters/workers/pool.go`):

- `process` error → classified as crash → `JobQueue.Fail(ctx, jobID, err)`; if `attempt < max_attempts`, the job goes back to `QUEUED` and another worker can claim it.
- `apply` error → classified as non-crash → `Complete(jobID, FAILED, err)`. We do not retry apply: it would duplicate ticket writes.
- `publish` error → `Complete(jobID, SUCCEEDED, "publish: <err>")`. The apply already landed; publish is its own idempotent operation.
- All succeed → `Complete(jobID, SUCCEEDED, "")`.

Either way, the `lock_key` is released once the row is no longer `RUNNING`, and any queued job with the same lock can now claim.

## What the caller sees

- The HTTP response to the transition returns immediately after step 4, with the new ticket state and cascade events.
- `GET /v1/jobs?ticket_id=<id>` returns every job that has touched this ticket (read uses the GIN index on `payload -> 'tickets'`).
- `GET /v1/tickets/{id}` shows the updated `confidence` and `complexity` once `apply` has run.

## Failure cases worth knowing

| What fails | What happens |
|---|---|
| The transition fails | The whole transaction rolls back — no status change, no job. |
| The enqueue fails | Same — transition is rolled back. |
| The ticket is not workable | Transition commits, no job enqueued, response has `enqueued: false`. |
| The worker crashes mid-`process` | The job stays `RUNNING` until a reaper or restart flips it back to `QUEUED` with an attempt increment. Details in [job-queue.md](./job-queue.md). |
| The container leaks | The evaluation reaper (`adapters/workers/evaluation/reaper.go`) sweeps it on schedule. |
| LLM rate-limits | Crash-classified; retried. |
| GitHub clone auth fails | Crash-classified; retried. Repeated failures eventually land the job in `FAILED`. |

## Sequence, compressed

```
Client ─► HTTP handler ─► Transition UC ─► TransitionService
                                 │
                                 └─► Enqueue UC ─► JobQueue.Enqueue  (same tx)
                                 ▲
                                 └── Tx commits

Worker pool (loop)
    ─► JobQueue.Claim
    ─► Evaluation handler
         ─► process  (clone, container, LLM)
         ─► apply    (update ticket + insert evaluation, tx)
         ─► publish  (idempotent outbound)
    ─► JobQueue.Complete | Fail
```
