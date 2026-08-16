# POST /v1/tickets/{ticketId}/threads

Creates a `DISCUSSION` or `CHAT` thread on a ticket (`SYSTEM` is provisioned with the ticket; `ASSISTANT` uses `/v1/assistant/threads`). Threads are visible via [list-ticket-threads.md](./list-ticket-threads.md); messages are added via [create-thread-message.md](./create-thread-message.md).

## Entry

Start a conversation stream attached to a ticket.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.CreateThread`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | `{ "type": "DISCUSSION" \| "CHAT" }` — required |

## Handler (`CreateThread`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. `createThread.Execute` with org, ticket ID, type.
3. `201 Created` — `{ "id": "<threadId>" }`.

## Use case `threads/create.Execute`

1. Ticket + tracker org guard.
2. Validate thread type (`SYSTEM` and `ASSISTANT` rejected).
3. `EntitlementsService.Check` with `FeatureThreadsPerTicket`, requested 1, subject = ticket ID. Limit reached → **402**; no thread row is written.
4. `ticket.Thread{ TicketID, Type }`; `TicketRepository.CreateThread`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID`, `CreateThread` | `threads.go` → `INSERT INTO thr_threads` + `thr_ticket_threads` |
| `TicketTrackerRepository` | `GetByID` | Org guard on `tkt_trackers` |

`forbid(projectID, "tickets", "update")`. Missing `type` in body → **400**. Org/ticket guard failures → **400** (`ticket not found` string). **201** with new thread UUID.

## Effects

Inserts thread row.

## Response

`201 Created` — `{ "id" }`

**402** `{ "error": "plan limit reached", "code": "plan_limit_reached", "feature": "threads_per_ticket", "limit", "current" }` when the per-ticket thread quota is exhausted.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/thread_create.go` |
| Use case | `core/application/usecases/tickets/resources/threads/create/create_thread_usecase.go` |
