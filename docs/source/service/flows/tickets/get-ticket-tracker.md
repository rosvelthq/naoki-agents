# GET /v1/ticket-trackers/{ticketTrackerId}

Returns one ticket tracker by ID within the current organization. Trackers are listed via [list-project-ticket-trackers.md](./list-project-ticket-trackers.md) and deleted via [delete-ticket-tracker.md](./delete-ticket-tracker.md).

## Entry

Client needs tracker metadata (name, alias, integration) before operating on tickets under that tracker.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `TicketsHandler.GetTracker` (no `requirePrjPerm` on the route; project RBAC runs inside the handler).

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `ticketTrackerId` |

## Handler (`GetTracker`)

1. `projectIDByTracker` — `TicketTrackerRepository.GetByID`; 404 if missing.
2. `forbid(projectID, "tickets", "read")` via `PermissionEnforcer.CanInProject`.
3. `getTracker.Execute` with org ID and tracker ID.
4. Map to `TrackerDTO`; `200 OK`.

## Use case `trackers/get.Execute`

1. `TicketTrackerRepository.GetByID(ctx, trackerID)`.
2. Reject if nil or `OrganizationID != cmd.OrganizationID` (same error shape as not found).

## Adapters

| Port | Method | PostgreSQL |
|------|--------|------------|
| `TicketTrackerRepository` | `GetByID` | `tickettrackerrepository/postgresql/get_by_id.go` → `tkt_trackers` (handler + use case) |
| `PermissionEnforcer` | `CanInProject` | Handler `forbid(projectID, "tickets", "read")` |

Handler `projectIDByTracker` → **404** `"tracker not found"` when row missing. Use case distinguishes missing tracker vs org mismatch; both return `tracker not found: {id}` → handler **400** (handler pre-check already loaded tracker for project ID). **200** with `TrackerDTO` on success.

## Effects

Read-only.

## Response

`200 OK` — `{ "id", "name", "alias", "integration" }`

`404` if tracker unknown to handler pre-check; `403` forbidden; `400` use-case errors.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/tracker_get.go`, `handler.go` (`projectIDByTracker`, `forbid`) |
| Use case | `core/application/usecases/tickets/resources/trackers/get/get_tracker_usecase.go` |
