# POST /v1/ticket-trackers/{ticketTrackerId}/tickets

Creates a ticket in the given tracker. New tickets start in domain default status (typically backlog), not TODO. Tickets are listed via [list-tickets-by-tracker.md](./list-tickets-by-tracker.md) and inspected via [get-ticket.md](./get-ticket.md). Status changes via [transition-ticket-status.md](./transition-ticket-status.md).

## Entry

User or workbench adds work item under a tracker.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.CreateTicket`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketTrackerId` |
| Body JSON | `name` (required), `description` (required), `priority` (optional int) |

Handler rejects empty `name` or `description` before the use case.

## Handler (`CreateTicket`)

1. `projectIDByTracker` → `forbid(..., "tickets", "create")`.
2. Decode `CreateTicketRequest`.
3. `createTicket.Execute` with account ID, org ID, tracker ID, name, description, priority.
4. `201 Created` with `TicketSummaryDTO`.

## Use case `tickets/create.Execute`

1. `TicketTrackerRepository.GetByID` — must belong to the current organization.
2. `ticket.NewTicket(trackerID, name, description)`; set `CreatorAccountID`, optional priority/status.
3. If requested status is `CANCELLED`, skip the quota check (cancelled tickets are not counted).
4. Otherwise `EntitlementsService.Check` with `FeatureTickets`, requested 1, `tracker.OrganizationID`. Limit reached → **402**; no ticket row is written.
5. `TicketRepository.Create(ctx, ticket)` → new ID.
6. `ticketthreads.EnsureDefaults` creates SYSTEM + DISCUSSION threads. SYSTEM threads do **not** consume `FeatureThreadsPerTicket`.

## Adapters

- `output.TicketTrackerRepository.GetByID`
- `output.TicketRepository.Create`

## Effects

Inserts ticket row. Does not enqueue evaluation (enqueue runs only on transition to TODO with workable assignment — see [transition-ticket-status.md](./transition-ticket-status.md)).

## Response

`201 Created` — `{ "id", "name", "status", "priority", "confidence?", "complexity?" }`

**402** `{ "error": "plan limit reached", "code": "plan_limit_reached", "feature": "tickets", "limit", "current" }` when the ticket quota is exhausted.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/create_ticket.go`, `dto.go` |
| Use case | `core/application/usecases/tickets/resources/tickets/create/create_ticket_usecase.go` |
| Domain | `core/domain/ticket` (`NewTicket`) |
