# Job TICKETS_EXECUTION

Runs the agentic implementation loop for a single ticket in a repo image, records an execution attempt, updates ticket state, opens PRs, and enqueues [CODE_REVIEW](./run-code-review.md) jobs from the publish phase. Enqueued from [TICKETS_EVALUATION](./run-ticket-evaluation.md) apply; requires a succeeded [NAOKIFILE_EVALUATION](./run-naokifile-evaluation.md) build.

## Entry

`orc_jobs.kind = 'TICKETS_EXECUTION'`. Pool claim per kind; no `IsHandleable` on this handler.

**Who enqueues**

| Trigger | Source |
|---------|--------|
| TICKETS_EVALUATION apply (MEDIUM_OR_LOWER) | `evaluation/apply` |
| `scripts/service/jobsgen` | Backfill |

**Payload**: same shape as evaluation — `processevaluation.Payload` with **exactly one** ticket UUID in `tickets`. Handler rejects `len(tickets) != 1`.

Requires succeeded `repo_image_builds` for linked repos (process may return `StoppedReasonNoRepoImage`).

## Pool lifecycle

Standard pool (`pool.go`):

- **process** crash-class → `Fail` (retry).
- **No repo image** — handler returns `workers.ErrBlocked` → legacy path → `Snooze` 5 minutes (no attempt row written in process).
- **apply / publish** — terminal classification via `workers.FromExecutionAttempt` (FAILED / UNWORKABLE); apply failure must not retry (would duplicate CODE_REVIEW enqueues).

## Handle phases

Adapter: `adapters/workers/execution.Handler` — **process → apply → publish**.

### 1. Process — `tickets/execution/process.UseCase.Execute`

- Resolves tracker, VCS links, installation, latest image digest, NAOKIFILE (resolver + parser), runtime env/secrets (`declaredreqs`).
- **Hatsu agent loop** (`hatsuloop`) on `LLMAgent` — separate from single-turn `LLMClient` used by evaluation/decomposition.
- Container work via `EnvironmentsProvider`; image ref from `repo_image_builds` + local registry env when configured.
- Returns `Result` with `Attempt`, `Outcomes`, PR metadata; may include terminal failure outcomes still passed to apply.

### 2. Apply — `tickets/execution/apply.UseCase.Execute`

- Persists `ticket_executions` attempt row, updates ticket status from outcomes.
- Appends execution-related `tkt_events`.
- Does **not** enqueue CODE_REVIEW (PR numbers known only after publish).

### 3. Publish — `tickets/execution/publish.UseCase.Execute`

- VCS operations to open/update PRs (`VCSProviderRegistry`).
- `enqueueCodeReviews`: one `CODE_REVIEW` job per opened PR (`JobQueue.Enqueue` with PR-scoped payload).

## Bootstrap registration

Inside evaluation jobs block, **only if** `deepseekagent` (LLMAgent) initializes successfully (`NAOKI_DEEPSEEK_API_KEY`):

- `processexecution.NewUseCase(containerRuntime, vcsRegistry, ..., hatsuloop, Config{ImageRefHost, ImageRefRepo})`
- `applyexecution`, `publishexecution`
- `pool.Register(executionworker.New(...), cfg.ExecutionWorkers)` (`NAOKI_EXECUTION_WORKERS`)

If LLM agent missing, EXECUTION and CODE_REVIEW workers are not registered.

## Effects

| Target | Change |
|--------|--------|
| `ticket_executions` | attempt rows |
| `tickets` / `tkt_events` | status + audit |
| VCS | branches, PRs |
| `orc_jobs` | CODE_REVIEW per PR |

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/execution/handler.go` |
| Process / Apply / Publish | `source/service/core/application/usecases/tickets/execution/{process,apply,publish}/` |
| Publish enqueue CR | `execution/publish/use_case.go` (`enqueueCodeReviews`) |
| Bootstrap | `bootstrap.go` (~1062–1124) |
| Execution status mapper | `source/service/adapters/workers/jobstatus.go` (`FromExecutionAttempt`) |
