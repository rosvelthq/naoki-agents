# POST /v1/tickets/{ticketId}/threads

Creates a discussion thread on a ticket (e.g. user vs agent channel types). Threads are visible via [list-ticket-threads.md](./list-ticket-threads.md); messages are added via [create-thread-message.md](./create-thread-message.md).

## Entry

Start a conversation stream attached to a ticket.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.CreateThread`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketId` |
| Body JSON | `{ "type": "<thread type>" }` — required |

## Handler (`CreateThread`)

1. `projectIDByTicket` → `forbid(..., "tickets", "update")`.
2. `createThread.Execute` with org, ticket ID, type.
3. `201 Created` — `{ "id": "<threadId>" }`.

## Use case `threads/create.Execute`

1. Ticket + tracker org guard.
2. `ticket.Thread{ TicketID, Type }`; `TicketRepository.CreateThread`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `GetByID`, `CreateThread` | `threads.go` → `INSERT INTO tkt_threads (ticket_id, type, created_at) RETURNING id` |
| `TicketTrackerRepository` | `GetByID` | Org guard on `tkt_trackers` |

`forbid(projectID, "tickets", "update")`. Missing `type` in body → **400**. Org/ticket guard failures → **400** (`ticket not found` string). **201** with new thread UUID.

## Effects

Inserts thread row.

## Response

`201 Created` — `{ "id" }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/thread_create.go` |
| Use case | `core/application/usecases/tickets/resources/threads/create/create_thread_usecase.go` |
