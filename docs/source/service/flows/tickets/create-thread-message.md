# POST /v1/threads/{threadId}/messages

Appends a user-authored message to a thread. Messages are visible via [list-thread-messages.md](./list-thread-messages.md). Threads are created via [create-ticket-thread.md](./create-ticket-thread.md).

## Entry

User comment in a ticket thread from the workbench.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.CreateMessage`.

Thread routes mount under `/v1/threads/` with the same org-scoped mux as tickets. **No** handler-level `projectIDByTicket` / `forbid` — only org membership from `orgMw`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `threadId` |
| Body JSON | `{ "message": "<text>" }` — required |

## Handler (`CreateMessage`)

1. Decode body; validate non-empty `message`.
2. `createMessage.Execute` with `AccountID` from auth context, `ThreadID`, `Message`.
3. `201 Created` — `{ "id": "<messageId>" }`.

## Use case `messages/create.Execute`

1. Build `ticket.Message` with `AuthorUser`, `AccountID`, text.
2. `TicketRepository.CreateMessage(ctx, msg)`.

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketRepository` | `CreateMessage` | `messages.go` → `INSERT INTO thr_messages (...)` |

No `forbid` / `projectIDByTicket` — authorization stops at `orgMw` (org membership only). Human POST is **DISCUSSION only** (CHAT → sessions; SYSTEM → pipeline). Invalid JSON or empty `message` → **400**. Unknown `threadId` (FK) or insert failure → use case `create message: ...` → **400**. `AccountID` from JWT context is stored when present; `author` is fixed to `USER` in the use case.

## Effects

Inserts message row linked to thread (DB constraints enforce thread existence).

## Response

`201 Created` — `{ "id" }`

`400` if thread invalid or DB error surfaces as bad request.

## Code index

| Piece | Path |
|-------|------|
| Route | `routes.go` (`POST /v1/threads/{threadId}/messages`) |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/message_create.go` |
| Use case | `core/application/usecases/tickets/resources/messages/create/create_message_usecase.go` |
