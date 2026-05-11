# Flow: NAOKIFILE evaluation

How a linked repository acquires a buildable container image. End-to-end: from the trigger that enqueues a `NAOKIFILE_EVALUATION` job, through the worker's two-phase pipeline, to a row in `repo_image_builds`.

NAOKIFILE is the proprietary build/run format that lives at the root of a linked repository (or, when absent, in the database as a virtual draft). Spec: `.context/.naoki/NAOKIFILE.rules.md`.

## Triggers

A `NAOKIFILE_EVALUATION` job is enqueued from two places, both via `services/workspace (eval trigger)`:

| Trigger | Caller | Idempotency suffix |
|---|---|---|
| Repo linked to a project | `vcs/repositories/link` | none |
| Default-branch push | `vcs/webhooks/push` | head SHA |
| Operational backfill | SQL (`backfill-step15`) | `backfill-step15` |

Idempotency key: `repo:<id>:naokifile-evaluation[:suffix]`. Lock key: `repo:<id>` — two evaluations of the same repo serialize at the worker; different repos run in parallel.

## Sources of NAOKIFILE bytes

```
        committed blob              database draft
        ───────────────             ──────────────
        repo root: NAOKIFILE        virtual_naokifiles row
        OriginRepoBlob              OriginDatabase
              │                          │
              └────── precedence ────────┘
                  blob > database
```

`services/workspace (resolver)` enforces the rule. If the blob is present, its bytes win and the existing database draft is reported via `Response.SupersededOrigin` so the caller can nudge cleanup. The resolver itself is read-only; nothing is marked superseded here.

If both are missing, the resolver returns `workspace.ErrNotFound`. That signal is what triggers the agentic loop.

## Pipeline

The `naokifileevaluation` worker (`adapters/workers/naokifileevaluation/`) handles the job:

```
  claim NAOKIFILE_EVALUATION job
  ├─ unmarshal payload (repository_id)
  │
  ├─ FAST PATH: tryEvaluate
  │    workspace/evaluate_repo
  │    ├─ services/workspace (resolver)  → bytes
  │    ├─ parser.Parse      → struct + canonical bytes
  │    └─ build_image       → validate → fingerprint → exists?/build/verify/publish
  │    ├── success → upsert succeeded build row → Status=Succeeded
  │    ├── ErrNotFound → fall through to agentic loop
  │    └── other error → return to pool (crash-class? retry : terminal Failed)
  │
  └─ AGENTIC LOOP: up to MaxProposeAttempts (default 3)
       repeat
         workspace/propose_naokifile
         ├── ErrInvalidDraft → re-prompt with the bad draft + error
         └── success → canonical bytes
         parser.Parse(draft)
         virtuals.Upsert(repo_id, draft)
         tryEvaluate
         ├── success → Status=Succeeded
         └── failure → upsert failed build row, feed error to next prompt
       end
       budget exhausted → Status=Failed, note "agentic budget exhausted after N attempts: <prev err>"
```

### Why two phases

When a NAOKIFILE already exists somewhere, the work is deterministic and cheap — no LLM call needed. The fast path is the common case after the first run. The agentic loop is reserved for first-time linked repos with no committed NAOKIFILE.

### Why feed the error forward

Build failures are usually fixable by a small change to the NAOKIFILE (wrong base image, missing system package, bad workdir). The propose use case takes `PreviousDraft` + `PreviousError`; the LLM's next attempt is grounded in what just failed.

## `workspace/evaluate_repo` — the inner use case

```go
res, _ := resolver.Execute(ctx, workspace.Command{RepoID: cmd.RepoID})
parsed, _ := parser.Parse(ctx, res.Content)
built, _  := builder.Execute(ctx, build_image.Command{Naokifile: parsed.Naokifile})
return Response{
    Digest:      built.Digest,
    Fingerprint: built.Fingerprint,
    Cached:      built.Cached,
    Origin:      res.Origin,   // OriginRepoBlob | OriginDatabase
}
```

Strict precedence: an invalid committed blob fails here with the blob's error. We **do not** fall back to a database draft when the blob is bad — once committed, the blob is the source of truth.

## `workspace/build_image` — the cache and the safety rail

```
Validate(naokifile)
  ↓
fp = Fingerprint(naokifile)         // tag is excluded; same content → same fp
  ↓
ImageBuilder.Exists(fp) ── true ──► return cached digest, Cached=true
  ↓ false
ImageBuilder.Build(image, fp) → digest
  ↓
ImageBuilder.Verify(digest, verify.steps)
  ↓ failure → return error (NEVER publish a bad image)
ImageBuilder.Publish(digest, fp, tag)
```

Fingerprint is the cache identity. `IMAGE.TAG` is a human alias for operator readability and is **excluded** from the hash — same image content with different tag is one cache entry. `DEVELOPMENT.SCRIPTS` is also excluded (per-workspace, not per-image).

A verify failure aborts before publish: the registry never sees an image that didn't pass the spec's verify steps.

## `propose_naokifile` — the LLM drafter

Single-shot completion. Inputs:

- A bounded snapshot of the repo: tree listing + curated files (`Dockerfile`, `package.json`, `pyproject.toml`, `go.mod`, `Cargo.toml`, `Makefile`, `README*`, …) capped at 64 KB total. Truncates with `...[truncated]` rather than dropping a file.
- Previous attempt's draft + error, when present (post-failure re-prompt).

Output: a fenced ` ```yaml ` block plus an optional summary outside the fence. The use case extracts the body, injects a default `TAG: "autogen-v1"` if absent, then **parses and validates through the canonical parser** before returning. The bytes that land in `virtual_naokifiles` are the canonical re-marshal — never the raw LLM output.

Parse / validate failure returns `ErrInvalidDraft` with the raw draft attached, so the worker can echo it back next attempt without losing it.

## Persistence

Two tables.

### `virtual_naokifiles`

DB-stored draft, per (`repository_id`). Updated only by the worker:

- `Upsert(repo_id, content)` after a successful propose.
- `MarkSuperseded(repo_id)` when a committed blob first appears (currently called by the operator-facing flows; resolver is read-only).
- `Delete(repo_id)` for the operational wipe.

Step 15 of IP-184 wiped this table once after the format rules tightened; future format changes should reuse the same recipe (delete + re-enqueue) rather than versioning rows in place.

### `repo_image_builds`

One row per (`repository_id`, `fingerprint`). The worker upserts here so downstream consumers (execution, code review) can read "the current image for repo X" with a single indexed lookup, no queue scan.

| Status | When |
|---|---|
| `pending` | (reserved for future async builders) |
| `building` | (reserved) |
| `succeeded` | The fast path or a successful loop iteration just published a digest. |
| `failed` | A loop iteration's build/verify failed. The agentic loop continues. |

`Origin` records where the bytes came from (`OriginRepoBlob` or `OriginDatabase`). `Digest` is empty on non-Succeeded rows; `Error` is non-empty only on Failed rows.

## Failure handling

| Where | Classification | Effect |
|---|---|---|
| Payload unmarshal | terminal | `Failed` with `note = "payload: …"`. |
| Resolver: `ErrNotFound` | not an error | falls through to agentic loop. |
| Resolver: transport / DB error | crash-class | bubbles to pool → `JobQueue.Fail` → retry. |
| Parser error on resolved bytes | terminal | wrapped + bubbled. |
| Build / verify error in fast path | terminal | bubbled out — the blob is the source of truth, no fallback. |
| Build / verify error in loop | tool-class within loop | failed build row recorded, prompt augmented, next iteration. |
| Propose: `ErrInvalidDraft` | tool-class within loop | re-prompt with the unparseable draft. |
| Propose: LLM transport / repo snapshot fetch | crash-class | bubbles to pool. |
| Loop budget exhausted | terminal | `Failed` with note `"agentic budget exhausted after N attempts: <prev err>"`. |

The two retry budgets are independent: the agentic loop's `MaxProposeAttempts` is per-claim; the queue's `MaxAttempts` is per-job. A crash-class error consumes a queue attempt; a tool-class loop iteration consumes a propose attempt. See [error-handling.md](../error-handling.md).

## Operational backfill

When format rules tighten in a way the worker can't migrate in place (e.g. required `TAG`, `WORKDIR`, banning `&&` chains), the cheap-and-correct path is:

```sql
DELETE FROM virtual_naokifiles;
INSERT INTO jobs (kind, status, ..., idempotency_key, lock_key, ...)
SELECT 'NAOKIFILE_EVALUATION', 'QUEUED', ...,
       'repo:' || r.id || ':naokifile-evaluation:backfill-stepNN',
       'repo:' || r.id, ...
  FROM vcs_repositories r;
```

The fingerprint cache (`repo_image_builds`) absorbs identical rebuilds — wall-clock cost is bounded to genuinely changed images.

## Files

| Layer | Path |
|---|---|
| Domain | `core/domain/naokifile/`, `core/domain/repoimagebuild/` |
| Ports | `core/ports/output/{naokifileparser, naokifileblobreader, naokifilerepository, repoimagebuildrepository, imagebuilder}.go` |
| Use cases | `core/application/usecases/workspace/{evaluate_repo,propose_naokifile,build_image} + core/application/services/workspace` |
| Worker | `adapters/workers/naokifileevaluation/` |
| Parser | `adapters/naokifileparser/yaml/` |
| Blob reader | `adapters/naokifileblobreader/github/` |
| Image builder | `adapters/imagebuilder/ecs/` |
| Repositories | `adapters/repositories/{naokifilerepository, repoimagebuildrepository}/postgresql/` |
