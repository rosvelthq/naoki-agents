# POST /v1/assistant/threads/{id}/messages

Sends a user message to Assistant Chat and streams assistant output with SSE framing over `fetch`.

`POST /v1/chat/conversations/{id}/messages` is a legacy alias.

## Entry

User submits a message in an existing assistant chat conversation.

## HTTP chain

`middleware.Recovery()` -> `authMw` -> `orgMw` -> `requirePerm("chat", "use")` -> `ChatHandler.SendMessage`.

Chat routes and their aliases are registered only when `INTERNAL__CHAT__ENABLED=true`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id`, `Accept: text/event-stream` |
| Path | `id` conversation id |
| Body JSON | `{ "content": "<text>", "model": "openai/gpt-4o" }`; `model` optional when `INTERNAL__CHAT__DEFAULT_MODEL` is set |

The client uses `fetch` and reads `response.body`; native `EventSource` is not used because it cannot send a POST body.

## Preflight

Before the handler writes SSE headers, the send use case runs synchronous preflight:

1. Resolves the requested/default model and checks provider prefix.
2. Verifies the provider is configured; no mock fallback is allowed for chat.
3. Loads the conversation by `(organization_id, conversation_id)`.
4. Enforces Phase 1 ownership: `created_by` must match the authenticated account.
5. Rejects archived conversations (same not-found response as missing).
6. Acquires the conversation send lease.

Failures before this boundary return JSON HTTP errors: 400 invalid model/content, 404 not found/not owner, 409 busy lease, 503 provider unavailable. `Response.Events` is not set.

## Streaming

After preflight succeeds, `Execute` persists the user message and loads bounded history **before** returning `Response.Events`. Failures in that step return JSON HTTP errors and release the lease without opening SSE.

The handler sets SSE headers, then ranges `Response.Events` and encodes each `StreamEvent`. If SSE setup fails, the handler calls `send/library.Drain` so the lease is released without streaming.

The agent loop runs inside the sequence. If the client stops reading, the run context is cancelled and the lease is released with `interrupted=true` when the stream did not finish cleanly.

## Organization isolation and agent tools

The assistant is scoped to the **organization** from `X-Organization-Id`.

Read-only tools come from `assistantreads` (`services/chat/assistantreads/`). Tool arguments (`ticket_id`, optional `project_id`, `query`, etc.) select what to read within that org. When wired, `assistantwrites.HelpTools(accountID, threadID)` adds scoped actions such as creating tickets and starting sessions.

`naoki_list_tickets` lists across all projects in the org (paginated). Optional `project_id` narrows to one project.

### LIMIT-REPOS

`assistantreads` wires explicit output ports (tickets, trackers, projects, events, log). Internally it may assemble `ticketcontext.Repos` only to call existing loaders shared with job naoki tools. That shim is **not** part of the chat module's public contract. Exit path: refactor `ticketcontext` loaders to accept discrete ports, then remove the shim (see `docs/source/service/architecture/modules.md`).

## SSE events

Every event except `stream_end` includes `turn_id` in addition to the fields below.

| Event | Data |
|-------|------|
| `text_delta` | `{ "delta", "message_id" }` — incremental text chunk from the provider during the current assistant turn |
| `tool_call_started` | `{ "call_id", "name", "args", "message_id", "preview" }` |
| `tool_call_finished` | `{ "call_id", "status", "preview", "message_id" }` |
| `error` | `{ "code", "message" }` |
| `done` | `{ "stop_reason", "tokens", "credits_scaled", "credits_scale_factor", "plate_tokens", "plate_credits_scaled" }` |
| `message_committed` | `{ "message_id", "position" }` |
| `turn_ended` | `{ "status", "stop_reason" }` |
| `stream_end` | `{}` |

## Lease lifecycle

The lease is acquired before streaming and released in a defer after the run ends. The release is guarded by `lease_id`, so an expired lease that has been reassigned is not cleared by an older sender.

If the request context is cancelled after streaming starts, release marks the last assistant message as `interrupted=true`.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/chat/send.go` |
| SSE encoder | `source/service/adapters/httpapi/platform/handlers/chat/sse.go` |
| Use case | `source/service/core/application/usecases/chat/capabilities/messages/send/send_message_execute.go` |
| Stream events | `source/service/core/application/usecases/chat/capabilities/messages/send/library/stream_events.go` |
| Assistant read tools | `source/service/core/application/services/chat/assistantreads/` |
| Lease adapter | `source/service/adapters/repositories/chatrepository/postgresql/lease.go` |
| Prompt | `source/service/core/application/usecases/chat/capabilities/messages/send/library/system_prompt.go` |
