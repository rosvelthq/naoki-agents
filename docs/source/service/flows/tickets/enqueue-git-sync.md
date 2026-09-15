# POST /v1/tickets/{ticketId}/git-sync

Enqueues a `GIT_SYNC_BASE` job so the platform can boot the ticket workspace, merge the link `default_branch` into the exec branch, and close the environment. This is the product CTA for `branch_behind` (W3809). Job behavior: [run-git-sync-base.md](../jobs/run-git-sync-base.md).

## Entry

Workbench or API after detect/publish reports the branch is behind and the user confirms sync. Permission: same as transition (`tickets` / `transition`).

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.EnqueueGitSync`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body | none |

## Handler (`EnqueueGitSync`)

1. `projectIDByTicket` → `forbid(..., "tickets", "transition")`.
2. `gitsync/enqueue.UseCase.Execute` with `{ TicketID }`.
3. On error: `usecasehttperr.WriteUseCaseError`.
4. `202 Accepted` + `{ ticket_id, job_id, job_kind }`.

## Use case

Path: `usecases/tickets/capabilities/gitsync/enqueue/`.

1. Load ticket + tracker (org/project).
2. `JobDispatchService.Enqueue(gitsyncbase.JobRequest{…})`.
3. Return first stored job id and kind `GIT_SYNC_BASE`.

## Responses

| Status | When |
|--------|------|
| `202` | Job queued |
| `404` | Ticket not found |
| `403` | Forbidden |
| `4xx/5xx` | Enqueue / use-case failure |

## Code index

| Area | Path |
|------|------|
| Handler | `adapters/httpapi/platform/handlers/tickets/enqueue_git_sync.go` |
| Use case | `usecases/tickets/capabilities/gitsync/enqueue/` |
| Job request | `library/jobenqueue/gitsyncbase/` |
| Flow (job) | [run-git-sync-base.md](../jobs/run-git-sync-base.md) |
