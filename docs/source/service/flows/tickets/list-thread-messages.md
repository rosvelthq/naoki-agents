# GET /v1/threads/{threadId}/messages

Paginated messages in a thread, newest-first or per repository ordering. Messages are added via [create-thread-message.md](./create-thread-message.md). Threads are created via [create-ticket-thread.md](./create-ticket-thread.md).

## Entry

Render conversation history for a thread.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.ListMessages`.

No project-level `forbid` in handler (org scope only).

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `threadId` |
| Query | `offset`, `limit` |

`AccountID` is passed into the use case command but the list implementation does not filter by account today.

## Handler (`ListMessages`)

1. Parse pagination.
2. `listMessages.Execute` with account ID, thread ID, offset, limit.
3. Map `MessageDTO` chunk; `200 OK`.

## Use case `messages/list.Execute`

1. `TicketRepository.ListMessages(ctx, threadID, offset, limit)` — no org check in use case.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `ListMessages` | `messages.go` — `tkt_messages` for `ticket_thread_id`, `ORDER BY created_at ASC, id` |

No project `forbid`; org membership only. `AccountID` in command is unused by the use case today. Query/scan errors → **400**. **200** chunk with `offset`, `limit`, `total`.

## Effects

Read-only.

## Response

`200 OK` — items: `{ id, author, message, createdAt }`

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/message_list.go` |
| Use case | `core/application/usecases/tickets/resources/messages/list/list_messages_usecase.go` |
