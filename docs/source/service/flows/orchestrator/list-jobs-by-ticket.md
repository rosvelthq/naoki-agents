# GET /v1/jobs

Read-only history of unit-of-work jobs whose payload references a ticket — the rows created by [transition-ticket-status.md](../tickets/transition-ticket-status.md) and processed by job workers like [run-ticket-evaluation.md](../jobs/run-ticket-evaluation.md). Powers workbench evaluation status; does not enqueue or mutate jobs.

## Entry

Client passes `ticket_id` to see evaluation (and other) job rows for that ticket, newest first.

## HTTP chain

Registered only when `jobsH != nil` (evaluation worker enabled in `main`).

`middleware.Recovery()` → `authMw` → `orgMw` → `JobsHandler.ListByTicket`.

Route: `orgProtected.HandleFunc("GET /v1/jobs", jobsH.ListByTicket)` plus `protected.Handle("GET /v1/jobs", orgMw(orgProtected))`.

No `requirePrjPerm` and no project `forbid` in the handler.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Query | `ticket_id` (required UUID) |

`OrganizationID` is read from context and passed to the use case for symmetry; **job listing is not org-filtered yet**.

## Handler (`ListByTicket`)

1. Read `ticket_id` query; `400` if missing.
2. `listByTicket.Execute` with org ID and ticket ID.
3. Map each item to wire `Item` (`id`, `kind`, `status`, `attempt`, `maxAttempts`, `createdAt` RFC3339 UTC).
4. `200 OK` — `{ "items": [...] }`.

## Use case `orchestrator/listbyticket.Execute`

1. Validate non-empty `TicketID`.
2. `JobQueue.ListByTicketID(ctx, ticketID)` — PostgreSQL adapter matches jobs whose JSON payload `tickets` array contains the ID (`adapters/jobqueue/postgresql/list_by_ticket.go`).

## Adapters

- `output.JobQueue.ListByTicketID`

## Effects

None (read-only).

Enqueue path for new jobs: `POST /v1/tickets/{ticketId}/transition` → [transition-ticket-status.md](../tickets/transition-ticket-status.md) → [run-ticket-evaluation.md](../jobs/run-ticket-evaluation.md).

## Response

`200 OK`:

```json
{
  "items": [
    {
      "id": "...",
      "kind": "EVALUATION",
      "status": "PENDING",
      "attempt": 0,
      "maxAttempts": 3,
      "createdAt": "2026-05-16T12:00:00Z"
    }
  ]
}
```

`400` missing `ticket_id` or use-case error.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/jobs/handler.go` |
| Use case | `core/application/usecases/orchestrator/listbyticket/use_case.go` |
| Port | `core/ports/output/jobqueue.go` (`ListByTicketID`) |
| Wiring | `platform.NewJobsHandler`, `presentation/service/main.go` |
