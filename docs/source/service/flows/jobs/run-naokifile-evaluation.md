# Job NAOKIFILE_EVALUATION

Resolves a linked repository's NAOKIFILE (committed blob, virtual draft, or agent-generated draft), builds an OCI image, persists `repo_image_builds`, and optionally runs project-level smoke. Downstream ticket evaluation snoozes until a succeeded build exists for every project repo.

## Entry

`orc_jobs` row with `kind = 'NAOKIFILE_EVALUATION'`, `status = 'QUEUED'`. Worker pool claims it — no HTTP handler.

**Who enqueues**

| Trigger | When | Idempotency suffix |
|---------|------|-------------------|
| [link-repository-to-project.md](../vcs/integrations/link-repository-to-project.md) | Same transaction as `vcs_repository_links` insert | (empty) |
| [create-repository-from-template.md](../vcs/repositories/create-repository-from-template.md) | After repo + link | `"create"` |
| [receive-github-webhook.md](../vcs/webhooks/receive-github-webhook.md) | Default-branch `push` on known linked repo | head SHA |

`orchestration.Service.EnqueueEvaluation(ctx, repositoryID, suffix)` → `job.New(KindNaokifileEvaluation, {"repository_id":...}, idempotency)`.

- Idempotency: `repo:{repositoryId}:naokifile-evaluation` + optional `:{suffix}`.
- `LockKey`: `repo:{repositoryId}` (one RUNNING eval per repo).

Enqueue is wired whenever PostgreSQL job queue exists — **not** gated on `NAOKI_JOBS_ENABLED` (bootstrap comment: link/transition paths must enqueue even when ticket workers are off).

## Pool: claim → Handle → terminal write

Same pool semantics as [run-ticket-evaluation.md](./run-ticket-evaluation.md) (`pool.go`: Claim, Complete, Fail, Snooze). NAOKIFILE handler has **no** `IsHandleable` gate.

Worker ID: `{base}-NAOKIFILE_EVALUATION-{n}`. Bootstrap registers **5** goroutines when `vcsRegistry != nil` (`bootstrap.go` ~1021).

**Bootstrap gates (worker registration)**

| Prerequisite | Effect if missing |
|--------------|-------------------|
| VCS registry configured | Handler not registered |
| `NAOKI_JOBS_ENABLED` | **Not required** for this kind |
| Container runtime | Optional: enables smoke + container agent loop; propose-only path still runs |
| DeepSeek / mock LLM | Propose loop; agent loop needs DeepSeek agent + runtime |

## Payload

JSON: `{"repository_id":"<uuid>"}` (`orchestration.Payload`).

## Handle phases

Driving adapter: `adapters/workers/naokifileevaluation.Handler`.

```mermaid
flowchart TD
  claim[Claim] --> parse[Unmarshal payload]
  parse --> fast[tryEvaluate: evaluate_repo + smoke]
  fast -->|terminal| ok[Succeeded]
  fast -->|repairable fail| loop{agent loop or propose loop}
  loop --> propose[propose_naokifile]
  propose --> persist[persist_virtual_draft]
  persist --> eval[tryEvaluateWithSmoke]
  eval -->|ok| ok
  eval -->|smoke tool fail| feedback[FeedbackSmokeFailed]
  eval -->|build fail| feedback2[FeedbackBuildFailed]
  feedback --> propose
  feedback2 --> propose
  loop -->|budget exhausted| fail[Failed terminal]
```

### 1. Fast path — `evaluate_repo.UseCase.Execute`

- `resolverepofile` → committed `.naoki/NAOKIFILE` blob or `virtual_naokifiles` row.
- `yaml.Parser` + `buildimage` → digest; upsert `repo_image_builds` **Succeeded**.
- Optional `SmokeOrchestrator.SmokeAfterBuild` (workflow SETUP/CHECK via `imagesmokerruntime`).
- **Terminal success** when evaluate + smoke pass.
- **Repairable** failures (`ErrNotFound`, parse/build strings) → fall through to agent/propose loop.
- **`ErrAwaitingConfiguration`** (unresolved runtime secrets) → terminal **Failed** (no retry).
- **`ErrRuntimeUnavailable` / `ErrInfrastructure`** → return `error` → pool **Fail** / retry.

### 2. Container agent loop (optional)

When `containerRuntime` + DeepSeek `LLMAgent` wired (`WithAgentLoop`): clone repo, tool loop (`naokifile_write`, `naokifile_edit`, `done`). Replaces propose loop for that deployment. Budget: `DefaultMaxProposeAttempts` (10). Exhaustion → terminal Failed.

### 3. Agentic propose loop (default without agent loop)

Up to 10 iterations:

1. `propose_naokifile.Execute` — LLM draft from repo snapshot + typed `Feedback`.
2. `ErrInvalidDraft` → feedback, continue (counts toward budget).
3. Transport/snapshot errors → crash-class → queue retry.
4. `persist_virtual_draft` → `naokifilerepository/postgresql` (`virtual_naokifiles`).
5. `tryEvaluateWithSmoke` — on failure `recordFailed` → `repo_image_builds` **Failed** + feedback (`FeedbackBuildFailed` or `FeedbackSmokeFailed`).
6. Duplicate fingerprint in same job → skip build, re-prompt.

### Crash vs tool errors

| Outcome | Handler | Pool |
|---------|---------|------|
| Tool: invalid draft, build fail, smoke verdict fail | `HandlerResult{Failed}` or loop | Terminal on exhaustion |
| Crash: LLM down, `ErrRuntimeUnavailable`, persist infra | `return nil, err` | Fail → requeue + backoff |
| Bad payload / empty repo id | `HandlerResult{Failed}` | Terminal |

## Adapters

| Port | Implementation | Used for |
|------|----------------|----------|
| `evaluate_repo` | `usecases/workspace/evaluate_repo` | resolve + parse + build |
| `propose_naokifile` | `usecases/workspace/propose_naokifile` | LLM drafts |
| `NaokifileParser` | `adapters/naokifileparser/yaml` | parse + fingerprint |
| `NaokifileRepository` | `repositories/naokifilerepository/postgresql` | virtual drafts |
| `RepoImageBuildRepository` | `repositories/repoimagebuildrepository/postgresql` | `Upsert` succeeded/failed |
| Blob reader | `naokifileblobreader/github` | committed NAOKIFILE |
| Smoke | `workers/naokifileevaluation/smokeorch` | post-build smoke |

## Effects

| Store | Change |
|-------|--------|
| `virtual_naokifiles` | Agent/propose drafts |
| `repo_image_builds` | Succeeded or Failed rows per fingerprint |
| `orc_jobs` | FINISHED / retry per pool rules |
| OCI / runtime | Image build + optional smoke container |

Unblocks [run-ticket-evaluation.md](./run-ticket-evaluation.md) `IsHandleable` (requires succeeded build per linked repo).

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/naokifileevaluation/handler.go` |
| Enqueue service | `source/service/core/application/services/orchestration/service.go` |
| Push enqueue | `source/service/core/application/usecases/vcs/webhooks/push/use_case.go` |
| Bootstrap | `source/service/presentation/service/internal/bootstrap/bootstrap.go` (~920–1022) |
| Kind | `source/service/core/domain/job/kind.go` |
