# GET /v1/tickets/{ticketId}/threads

Lists threads on a ticket with pagination. Threads are created via [create-ticket-thread.md](./create-ticket-thread.md); messages are listed via [list-thread-messages.md](./list-thread-messages.md).

## Entry

Pick a thread before loading messages.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.ListThreads`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Query | `offset`, `limit` |

## Handler (`ListThreads`)

1. `projectIDByTicket` → `forbid(..., "tickets", "read")`.
2. `listThreads.Execute`; map `ThreadDTO` chunk; `200 OK`.

## Use case `threads/list.Execute`

1. Ticket + tracker org guard.
2. `TicketRepository.ListThreads(ctx, ticketID, offset, limit)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID` | Org guard |
| `TicketTrackerRepository` | `GetByID` | Org guard |
| `TicketRepository` | `ListThreads` | `threads.go` — `thr_threads` via `thr_ticket_threads` for `ticket_id`, `ORDER BY created_at DESC, id`, window `count(*) OVER()` for total |

`forbid(projectID, "tickets", "read")`. Pagination: `httputil.PaginationFromRequest` (default offset 0, limit 20, max 1000). List/query errors → **400**.

## Effects

Read-only.

## Response

`200 OK` — items: `{ id, type }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/thread_list.go` |
| Use case | `core/application/usecases/tickets/resources/threads/list/list_threads_usecase.go` |
