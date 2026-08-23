# Session interrupt and inbound queue

Interactive session chat separates **turn execution** (`POST …/messages`, SSE-only) from **mid-turn steering** (inbound APIs). Agentic follows the same model later.

## Four frontend-selectable behaviors

| # | Intent | Call |
|---|---|---|
| 1 | Hard interrupt | `POST /v1/sessions/{ticketId}/interrupt` `{}` |
| 2 | Queue steering input | `POST /v1/sessions/{ticketId}/inbound` `{ "content": "…" }` |
| 3 | Steer next loop iteration | `POST …/inbound/pressure` `{}` or `{ "mode": "next_iteration" }` (retargets **existing** pending rows) |
| 4 | Queue until turn end | `POST …/inbound/pressure` `{ "mode": "after_turn" }` (relax pending rows back to after_turn) |

Idle send starts a turn via `POST …/messages`. Prefer `Accept: text/event-stream` for live tokens; without it the API returns **202** and the turn continues server-side (lease + `MESSAGE_UPSERT` realtime). Disconnecting the client does **not** cancel the turn.

While busy, send returns **409**; use inbound enqueue instead.

## HTTP chain

`Recovery → authMw → orgMw → requirePerm("session","use") → handler`

## Interrupt (kill only)

1. Ensure session + membership.
2. Cancel in-process turn gate (cooperative `ctx` → loop `CANCELLED`).
3. JSON `{ interrupted, leaseHeld }` only — no message body, no enqueue.

## Inbound enqueue (KISS)

1. Resolve session + membership (lazy provision on first use).
2. Persist user chat row + `tkt_session_inbound` row with delivery **`after_turn`** (always).
3. **202** `{ inboundId, messageId, delivery }` where `delivery` is always `after_turn`.

New messages are parked until the current turn ends. To steer mid-loop, call **pressure** first (retargets pending rows), then enqueue if needed.

## Inbound pressure (one-shot)

1. Flip delivery on **all pending** inbound rows only — no persistent session preference.
2. Default / omitted `mode` → `next_iteration` (pressure).
3. Optional `{ "mode": "after_turn" }` → relax pending rows back to after_turn.
4. **200** `{ delivery, updatedCount }`.

Pressure does not affect future enqueues; each enqueue still uses `after_turn` unless you pressure again before the agent claims those rows.

## Inbound list / update / delete

- `GET …/inbound` — pending rows for the session.
- `PATCH …/inbound/{inboundId}` — edit pending content/attachments; **404** if missing, **409** if not pending.
- `DELETE …/inbound/{inboundId}` — cancel pending row **and delete** the linked USER `thr_messages` bubble; **204** on success.

## Get session

`GET /v1/sessions/{ticketId}` returns session metadata (lease, threads, turn count). There is no persistent `inboundMode`.

## Runtime

- `sessions/turngate` — per-process cancel registry (multi-replica interrupt is best-effort).
- `next_iteration` — claimed between agent-loop iterations and injected into the live transcript (message already persisted at enqueue).
- `after_turn` — claimed only when a turn stops with **`DONE`** (not on `CANCELLED` / interrupt, not on `AWAITING_USER`). Chained follow-up under the same lease (max 5).
- Interrupt leaves pending inbound rows untouched for edit / pressure / retract until the user starts another turn.
- Thread order uses `thr_messages.published_at` (agent reading order). `created_at` stays enqueue/create time. Queued inbound inserts with `published_at = NULL`; claim sets `published_at = now()`. List: `ORDER BY published_at ASC NULLS LAST, id`.

## Related issues

`.context/issues/session-interrupt-and-inbound-pr.md`, `session-agent-interrupt-missing.md`, `session-inbound-message-queue-modes.md`.

## Workbench (dev UI)

Session page (`AppSessionPage`):

- Idle → **Send** starts a turn (`POST …/messages`; SSE for live tokens, or **202** without Accept stream).
- Busy → composer stays open; submit **Queue**s via `POST …/inbound` (always `after_turn`).
- **Stop** / interrupt cancels the local turn only; queued rows stay pending.
- Pending panel: list / edit / retract; **Pressure** / **Relax** call `POST …/inbound/pressure`.
- Thread paint freezes for the owning SSE turn (even on empty history); `MESSAGE_UPSERT` refreshes messages + inbound so queue clears when `after_turn` is claimed.
- Client helpers: `src/lib/sessionInbound.ts`.
- Lease reconnect poll only if this tab lost the stream; turn keeps running server-side.
