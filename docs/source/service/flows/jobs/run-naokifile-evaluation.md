# Job NAOKIFILE_EVALUATION

Resolves a linked repository's NAOKIFILE (committed blob, virtual draft, or agent-generated draft), builds an OCI image, persists `wsp_image_builds` rows, and optionally runs project-level smoke. Downstream ticket evaluation snoozes until a succeeded build exists for every project repo.

## Entry

`orc_jobs` row with `kind = 'NAOKIFILE_EVALUATION'`, `status = 'QUEUED'`. Worker pool claims it — no HTTP handler.

**Who enqueues**

| Trigger | When | Idempotency suffix |
|---------|------|-------------------|
| [link-repository-to-project.md](../vcs/integrations/link-repository-to-project.md) | Same transaction as `vcs_links` insert | (empty) |
| [create-repository-from-template.md](../vcs/repositories/create-repository-from-template.md) | After repo + link | `"create"` |
| [receive-github-webhook.md](../vcs/webhooks/receive-github-webhook.md) | Default-branch `push` on known linked repo | head SHA |

`JobDispatchService.Enqueue(ctx, naokifileevaluation.JobRequest{RepositoryID, IdempotencySuffix: suffix})` — payload built in `library/jobenqueue/naokifileevaluation`.

- Idempotency: `repo:{repositoryId}:naokifile-evaluation` + optional `:{suffix}`.
- `LockKey`: `repo:{repositoryId}` (one RUNNING eval per repo).

Enqueue is wired whenever PostgreSQL job queue exists — **not** gated on `INTERNAL__JOBS__ENABLED` (bootstrap comment: link/transition paths must enqueue even when ticket workers are off).

## Pool: claim → Handle → terminal write

Same pool semantics as [run-ticket-evaluation.md](./run-ticket-evaluation.md) (`pool.go`: Claim, Complete, Fail, Snooze). NAOKIFILE handler has **no** `IsHandleable` gate.

Worker ID: `{base}-NAOKIFILE_EVALUATION-{n}`. Bootstrap registers **5** goroutines when `vcsRegistry != nil` and environments + LLM are wired.

**Bootstrap gates (worker registration)**

| Prerequisite | Effect if missing |
|--------------|-------------------|
| VCS registry configured | Handler not registered |
| `INTERNAL__JOBS__ENABLED` | **Not required** for this kind |
| Environments provider + LLM | Required for agent loop (draft path) |
| Container runtime | Required for agent loop (clone + exploration) |

## Payload

JSON: `{"repository_id":"<uuid>"}` — encode via `library/jobenqueue/naokifileevaluation`; decode in `source/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload`.

## Handle phases

Driving adapter: `adapters/workers/naokifileevaluation.Handler` (thin; delegates to `source/service/core/application/usecases/workspace/capabilities/naokifile/evaluation`).

```mermaid
flowchart TD
  claim[Claim] --> parse[Unmarshal payload]
  parse --> fast[tryEvaluate: evaluate_repo + smoke]
  fast -->|success| ok[Succeeded]
  fast -->|repairable fail| agentLoop[Hatsu agent loop]
  agentLoop --> explore[fs tools explore repo]
  explore --> setTool[set_naokifile tool]
  setTool -->|pipeline ok| ok
  setTool -->|retryable failure| agentLoop
  setTool -->|terminal config| fail[Failed]
  agentLoop -->|budget exhausted| fail
```

### 1. Fast path — `evaluate_repo` + `finalize_repo_eval`

- `resolverepofile` → committed `.naoki/NAOKIFILE` blob or `wsp_naokifiles` row.
- `yaml.Parser` + `buildimage` → digest; upsert `wsp_image_builds` **Succeeded**.
- Optional `SmokeOrchestrator.SmokeAfterBuild` (workflow SETUP/CHECK via `imagesmokerruntime`).
- **Terminal success** when evaluate + smoke pass.
- **Repairable** failures (`ErrNotFound`, parse/build strings) → fall through to agent loop.
- **`ErrAwaitingConfiguration`** (unresolved WORKFLOWS.ENVIRONMENT variables / missing sensitive decrypt) → terminal **Failed** (no retry).
- **`ErrRuntimeUnavailable` / `ErrInfrastructure`** → return `error` → pool **Fail** / retry.

### 2. Hatsu agent loop — `naokifileagent.UseCase`

Single draft path when fast path does not succeed:

1. Bootstrap container, shallow-clone repo to `/workspace`.
2. Hatsu multi-turn loop with exploration tools (`list_dir`, `read_file`, `grep`, `run`) and **`set_naokifile`**.
3. **`set_naokifile`** (wide tool): parse/validate YAML → `persist_virtual_draft` → `evaluate_repo` → `finalize_repo_eval` (build, verify, publish, smoke). Returns **SUCCESS** only when the full pipeline passes; otherwise typed retryable feedback (phase + message + smoke log tail).
4. Budget: `DefaultMaxSetFailures` (10) failed `set_naokifile` calls per job; exhaustion → terminal **Failed**.

Legacy `propose_naokifile` worker loop is removed; propose snapshot logic may remain in the codebase for reuse but is not wired for this job kind.

### Crash vs tool errors

| Outcome | Handler | Pool |
|---------|---------|------|
| Tool: set_naokifile retryable failure | Hatsu continues | Terminal on exhaustion |
| Tool: awaiting_configuration | Terminal Failed | No retry |
| Crash: LLM down, clone infra, persist infra | `return nil, err` | Fail → requeue + backoff |
| Bad payload / empty repo id | `HandlerResult{Failed}` | Terminal |

## Adapters

| Port | Implementation | Used for |
|------|----------------|----------|
| Repository evaluation | `usecases/workspace/capabilities/repository/evaluate` | resolve + parse + build |
| Agent run | `usecases/workspace/capabilities/naokifile/run` | Hatsu loop + tools |
| Draft commit | `usecases/workspace/capabilities/naokifile/commit` | set_naokifile pipeline |
| `NaokifileParser` | `adapters/naokifileparser/yaml` | parse + fingerprint |
| `NaokifileRepository` | `repositories/naokifilerepository/postgresql` | virtual drafts |
| `RepoImageBuildRepository` | `repositories/repoimagebuildrepository/postgresql` | `Upsert` succeeded/failed |
| Blob reader | `naokifileblobreader/github` | committed NAOKIFILE |
| Smoke | `workers/naokifileevaluation/smokeorch` | post-build smoke |
| Agent loop engine | `services/agentloop/engines/hatsu` | multi-turn orchestration |

## Effects

| Store | Change |
|-------|--------|
| `wsp_naokifiles` | Agent drafts via set_naokifile |
| `wsp_image_builds` | Succeeded or Failed rows per fingerprint |
| `orc_jobs` | FINISHED / retry per pool rules |
| OCI / runtime | Image build + optional smoke container |

Unblocks [run-ticket-evaluation.md](./run-ticket-evaluation.md) `IsHandleable` (requires succeeded build per linked repo).

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/naokifileevaluation/handler.go` |
| Process use case | `source/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/` |
| Job payload | `source/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload/` |
| Agent use case | `source/service/core/application/usecases/workspace/capabilities/naokifile/run/run_naokifile_usecase.go` |
| set_naokifile tool | `source/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/setnaokifile/` |
| Enqueue | `services/jobdispatch/`, `library/jobenqueue/naokifileevaluation/` |
| Wire | `source/service/presentation/service/internal/bootstrap/wire/workers.go` |
| Kind | `source/service/core/domain/job/kind.go` |
