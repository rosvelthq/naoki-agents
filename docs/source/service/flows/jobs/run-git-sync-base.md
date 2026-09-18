# Job GIT_SYNC_BASE

Boots (or reuses) a ticket environment, merges `origin/<default_branch>` into the exec branch without force-push, then always tears the environment down. Product path for W3809 when detect reports `branch_behind` / merge is blocked.

## Entry

`orc_jobs.kind = 'GIT_SYNC_BASE'`. Worker registered when `PodDriver` is configured (same gate as environment boot/teardown).

**Who enqueues**

| Trigger | Use case |
|---------|----------|
| Publish (MergePR blocked) | Auto-enqueue with `publish_after=true` → 202 (no CTA) |
| Exec publish behind | Auto-enqueue (attempt still fails until sync) |
| `POST /v1/tickets/{ticketId}/git-sync` | Optional manual enqueue |

Keys: idempotency `git-sync-base:<ticketID>`; lock `org:<org>:project:<projectID>` when project is known. Max attempts: 1.

No SQL seed/migration: `orc_jobs.kind` is open `TEXT`; validity lives in `domain/job.Kind` (`KindGitSyncBase`).

## Pool lifecycle

Adapter: `adapters/workers/gitsyncbase.Handler`.

1. Decode payload (`ticket_id`, optional `environment_id` / `base_branch` / `head_branch` / `publish_after`).
2. `gitsync/process.UseCase.Execute`:
   - Resolve base from link `default_branch` (fallback `main`); head from exec branch `naoki/exec/<ticketID>/…` unless overridden.
   - Ensure RUNNING env (`ProvisionBooting` + `boot.UseCase`, or reuse active RUNNING).
   - `gitensure.Update` with `AllowInPlace=true`: fetch/deepen → `git merge origin/<base>` → push exec branch **without** `--force`.
   - **Clean conflict (Phase B):** `merge --abort`, code `merge_conflict` + paths (when resolve agent not wired).
   - **Phase C (resolve wired):** leave conflict markers → escalate deny-list (lockfiles/binaries) **or** agent loop (fs + git_commit, no `git_ensure`, no accept-theirs) → on success push → `branch_updated`; on fail abort → `merge_conflict`.
   - **Always** `lifecycle.Teardown` (D2/D6).
3. Handler returns `SUCCEEDED` with note `code=… closed=…`.
4. If `publish_after` and code is `ok` / `branch_updated` → re-enter Publish (`SkipAutoSync`) to MergePR + DONE. Skipped on `merge_conflict`.

## Detect / CTA (outside this job)

| Surface | Behavior |
|---------|----------|
| Publish (`publishticket`) | MergePR blocked → auto `GIT_SYNC_BASE` + `publish_after` |
| Exec publish | Behind → auto enqueue; no CTA button |
| Tool `git_ensure` | Detect in RUNNING workspace; optional in-place update |
| Library `gitensure` | Shared Detect/Update + codes + Phase C helpers |

## Effects

| Target | Change |
|--------|--------|
| Exec branch on origin | Merge commit when clean or Phase C resolve succeeds (no force) |
| `orc_environments` | Booted if needed; always torn down after attempt |
| Working tree | Never left mid-merge after job exit |

## Phase C rules

- No global accept-theirs / accept-ours.
- Deny-list escalate: lockfiles (`package-lock.json`, `yarn.lock`, …) and common binaries → abort + `merge_conflict` (no agent).
- `package.json` (and other source) is agent-resolvable.

## Code index

| Area | Path |
|------|------|
| Handler | `adapters/workers/gitsyncbase/` |
| Use case | `usecases/tickets/capabilities/gitsync/process/` (+ `process_gitsync_resolve.go`) |
| Resolve tools | `gitsync/process/library/resolve_tools.go` |
| Enqueue | `library/jobenqueue/gitsyncbase/` + `gitsync/enqueue` |
| Library | `library/gitensure/` |
| Agent tool | `library/tools/namespaces/git/gitensure/` |
| Publish | `usecases/tickets/capabilities/publishticket/` |
| Exec gate | `usecases/tickets/capabilities/ticketsexecution/publish/` |
