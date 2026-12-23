# GET /v1/projects/{projectId}/ticket-trackers

Lists ticket trackers belonging to a project. Trackers are the container for tickets (one default tracker is created with each project). Individual tracker detail via [get-ticket-tracker.md](./get-ticket-tracker.md); removable via [delete-ticket-tracker.md](./delete-ticket-tracker.md).

## Entry

Workbench or API client needs paginated trackers for a project before listing or creating tickets under a tracker.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("tickets", "read")` → `TicketsHandler.ListTrackers`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `projectId` |
| Query | `offset` (default 0), `limit` (default 20, max 1000) via `httputil.PaginationFromRequest` |

No body.

## Handler (`ListTrackers`)

1. Read `projectId` from path; parse pagination query.
2. Call `listTrackers.Execute` with `OrganizationID` from context and `ProjectID`.
3. Map each tracker to `TrackerDTO` (`id`, `name`, `alias`, `integration`).
4. Return `200` with `httputil.Chunk[TrackerDTO]`.

Dependencies: `listTrackers *listtrackers.UseCase` only (no handler-level `forbid`; RBAC is on the route).

## Use case `trackers/list.Execute`

1. `ProjectRepository.GetByID(ctx, organizationID, projectID)` — 404-style error if project missing or not in org.
2. `TicketTrackerRepository.ListByProject(ctx, projectID, offset, limit)` → items + total.

## Adapters

- `output.ProjectRepository.GetByID`
- `output.TicketTrackerRepository.ListByProject`

## Effects

Read-only; no queue rows or external calls.

## Response

`200 OK` — `{ "offset", "limit", "total", "items": [{ "id", "name", "alias", "integration" }] }`

Errors: `400` with use-case message (e.g. project not found); `401`/`403` from middleware.

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/tickets/tracker_list.go` |
| Use case | `core/application/usecases/tickets/resources/trackers/list/list_trackers_usecase.go` |
| Wiring | `source/service/presentation/service/internal/bootstrap/mux.go`, `platform.NewTicketsHandler` |
