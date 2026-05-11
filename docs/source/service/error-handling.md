# Error handling, retries, classification

Two distinct retry layers exist in the service. Conflating them produces either lost work or thundering herds. This page is the map.

## The two layers

| Layer | Where | What it retries | Budget |
|---|---|---|---|
| **Queue retry** | `JobQueue.Fail` → row back to `QUEUED` | One claimed job's *handler* call. | `attempts < max_attempts` (default 3). |
| **Adapter retry** | `shared/retry.WithRetry` | One call into a flaky external (LLM API, GitHub API). | `MaxRetries` (default 10), exponential backoff with jitter. |

The queue layer is *coarse*: re-run the whole handler. The adapter layer is *fine*: re-do one HTTP call inside an adapter. They do not stack into 3 × 10 by accident — the adapter layer hides transient-but-recoverable errors, only surfacing what the queue should care about.

## Queue layer: crash-class vs tool-class

`adapters/workers/handler.go:IsCrashClass(err)` is the gate. If true, the pool calls `JobQueue.Fail` and the row goes back to `QUEUED` (consuming an attempt). If false, the pool calls `JobQueue.Complete(Failed, err)` — terminal, no retry.

The crash-class set is **deliberately small and exact**:

| Sentinel | Meaning |
|---|---|
| `output.ErrRuntimeUnavailable` | Container runtime unreachable. The job didn't run. |
| `output.ErrResourceExhausted` | Host couldn't satisfy resource limits. The job didn't run meaningfully. |

Everything else is tool-class. A non-zero exit from a step, an LLM that returns garbage, a parser error, a domain validation failure — all of these are *outcomes of running the job once* and re-running has no reason to produce a different result. Retrying them just multiplies side effects.

### What about `context.Canceled`?

Special-cased. If the handler returns `context.Canceled` the pool writes nothing — the row is assumed to have already been moved to `Cancelled` by `JobQueue.Cancel`. Resurrecting it with a new terminal write would race that operation.

A shutdown that cancels mid-handler *after* a clean `Handle` return still gets a best-effort terminal write (see `pool.go:process`). Best-effort because the DB connection might be closing; failures there are logged at Debug, not Error.

## Adapter layer: `shared/retry`

Under `source/service/shared/retry/`. Used by LLM and HTTP-shaped adapters where transient infrastructure errors are expected.

### `ErrorClass`

```go
ClassTransient      // network blip, connection reset
ClassRateLimit      // 429
ClassServerError    // 500-599
ClassTimeout        // 408, context deadline
ClassBadRequest     // 400
ClassUnauthorized   // 401 / 403
ClassNotFound       // 404
ClassContextTooLong // prompt too long — surface for truncation
ClassPermanent      // everything else
```

`ErrorClass.Retryable()` returns true only for the first four. The rest fall straight through.

### `WithRetry`

```go
result, err := retry.WithRetry(ctx, retry.DefaultConfig(), classify, func(ctx context.Context) (T, error) {
    return doOneCall(ctx)
})
```

Defaults: 10 retries, 500 ms base delay, 32 s cap, exponential backoff with jitter, `Retry-After` header honoured when present.

Each adapter supplies its own `classify` because the error shapes differ. `ClassifyHTTPStatus(int)` covers status codes; `ClassifyConnError(err)` covers network-level errors by message inspection (transient patterns like `"connection reset"`, `"timeout"`, `"no such host"`).

### `*retry.Error`

Wraps an upstream error with classification metadata so callers can inspect `Class`, `StatusCode`, `RetryAfter`, etc. without parsing strings.

## Sentinel errors at the use-case boundary

When a use case has a callable outcome the caller branches on, it exports a sentinel:

| Sentinel | Use case | Meaning |
|---|---|---|
| `workspace.ErrNotFound` | `services/workspace` (resolver) | Neither blob nor database has bytes. |
| `propose_naokifile.ErrInvalidDraft` | `workspace/propose_naokifile` | LLM produced unparseable / invalid YAML. The agentic worker re-prompts; the queue does not retry. |
| `output.ErrNoJob` | `JobQueue.Claim` | No claimable row. Pool backs off. |
| `output.ErrNaokifileNotFound` | `NaokifileRepository.GetByRepoID` | Virtual repo has no row. |
| `output.ErrNaokifileBlobNotFound` | `NaokifileBlobReader.Get` | Repo blob missing on default branch. |
| `output.ErrFileNotFound` | `VCSProvider.GetFileContent` | VCS file lookup miss. |

Always check with `errors.Is`. Always wrap with `fmt.Errorf("…: %w", err)` when you need to add context but preserve the sentinel.

## Decision matrix

When you write a new handler or use case, place errors using this matrix:

```
                 ┌─ recoverable by re-running this exact code? ──┐
   error from… ──┤                                                │
                 ├─ yes, infra hiccup        ─→ wrap as crash-class
                 │                              (or one of the two
                 │                              ErrRuntimeUnavailable /
                 │                              ErrResourceExhausted sentinels)
                 │
                 ├─ yes, transient API blip  ─→ retry inside the adapter
                 │                              with shared/retry; the
                 │                              caller never sees it
                 │
                 ├─ no, this run produced    ─→ tool-class. Return the
                 │  a definite negative         error; the queue marks
                 │  outcome (parse error,      Failed without retry.
                 │  bad input, LLM garbage)
                 │
                 └─ no, but the loop wants   ─→ sentinel + special
                    to keep going                handling inside the
                    (e.g. ErrInvalidDraft)       handler (e.g. agentic
                                                 propose loop).
```

## Pool retry behaviour at a glance

```
handler returns               pool action               row state after
─────────────────             ─────────────             ───────────────
(result, nil)                 Complete(result.Status,   row.status = result.Status
   Status ∈ Succeeded|Failed    result.Note)            note = result.Note
                                                        lock key released

(_, err) crash-class          Fail(err)                 if attempt < max:
                                                          status = QUEUED
                                                          started_at = NULL
                                                          attempt unchanged*
                                                        else:
                                                          status = FAILED
                                                          note = err

(_, err) tool-class           Complete(FAILED, err)     status = FAILED
                                                        note = err
                                                        lock key released

(_, context.Canceled)         (no write)                row already CANCELLED
                                                        by JobQueue.Cancel
```

*Attempt is incremented on the next successful `Claim`, not on `Fail`. See [flows/job-queue.md](./flows/job-queue.md).

## Where the rules live

| File | Content |
|---|---|
| `adapters/workers/handler.go` | `Handler` interface, `HandlerResult`, `IsCrashClass`. |
| `adapters/workers/pool.go:process` | The decision matrix in code. |
| `core/ports/output/containerruntime.go` | `ErrRuntimeUnavailable`, `ErrResourceExhausted` sentinels. |
| `core/ports/output/jobqueue.go` | Queue contract — Enqueue / Claim / Complete / Fail / Cancel idempotency. |
| `shared/retry/retry.go` | Adapter-level retry wrapper. |
| `shared/retry/classify.go` | `ClassifyHTTPStatus`, `ClassifyConnError`, `ParseRetryAfter`, `IsPromptTooLong`. |
