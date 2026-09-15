# Job GIT_SYNC_BASE

Boots (or reuses) a ticket environment, merges `origin/<default_branch>` into the exec branch without force-push, then always tears the environment down. Product path for W3809 when detect reports `branch_behind` and in-place update is not available.

## Entry

`orc_jobs.kind = 'GIT_SYNC_BASE'`. Worker registered when `PodDriver` is configured (same gate as environment boot/teardown).

**Who enqueues**

| Trigger | Use case |
|---------|----------|
| `POST /v1/tickets/{ticketId}/git-sync` | [enqueue-git-sync](../tickets/enqueue-git-sync.md) after user confirms CTA |
| Future: session/agent tooling | `git_ensure` tool returns CTA; enqueue remains explicit |

Keys: idempotency `git-sync-base:<ticketID>`; lock `org:<org>:project:<projectID>` when project is known. Max attempts: 1.

No SQL seed/migration: `orc_jobs.kind` is open `TEXT`; validity lives in `domain/job.Kind` (`KindGitSyncBase`).

## Pool lifecycle

Adapter: `adapters/workers/gitsyncbase.Handler`.

1. Decode payload (`ticket_id`, optional `environment_id` / `base_branch` / `head_branch`).
2. `gitsync/process.UseCase.Execute`:
   - Resolve base from link `default_branch` (fallback `main`); head from exec branch `naoki/exec/<ticketID>/…` unless overridden.
   - Ensure RUNNING env (`ProvisionBooting` + `boot.UseCase`, or reuse active RUNNING).
   - `gitensure.Update` with `AllowInPlace=true`: fetch/deepen → `git merge origin/<base>` → push exec branch **without** `--force`.
   - Conflict → `merge --abort`, result code `merge_conflict` + paths; job still succeeds with note (handled outcome).
   - **Always** `lifecycle.Teardown` (D2/D6).
3. Handler returns `SUCCEEDED` with note `code=… closed=…`.

## Detect / CTA (outside this job)

| Surface | Behavior |
|---------|----------|
| Publish (`ticketsexecution/publish`) | Remote detect; on behind → fail `branch_behind` + CTA; **never** boots |
| Tool `git_ensure` | Detect in RUNNING workspace; optional in-place update; else CTA |
| Library `gitensure` | Shared Detect/Update + codes |

## Effects

| Target | Change |
|--------|--------|
| Exec branch on origin | Fast-forward/merge commit when clean (no force) |
| `orc_environments` | Booted if needed; always torn down after attempt |
| Working tree | Never left mid-merge |

## Out of scope (Phase C handoff)

Assisted conflict resolve inside the job (agent loop / child job). Lockfiles/binaries escalate; no accept-theirs global.

## Code index

| Area | Path |
|------|------|
| Handler | `adapters/workers/gitsyncbase/` |
| Use case | `usecases/tickets/capabilities/gitsync/process/` |
| Enqueue | `library/jobenqueue/gitsyncbase/` + `gitsync/enqueue` |
| Library | `library/gitensure/` |
| Agent tool | `library/tools/namespaces/git/gitensure/` |
| Publish gate | `usecases/tickets/capabilities/ticketsexecution/publish/` |
