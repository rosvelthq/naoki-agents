# HTTP API route coverage (integration E2E)

Maps each route in [`source/service/adapters/httpapi/platform/routes.go`](../../../../../source/service/adapters/httpapi/platform/routes.go) to tests under [`source/service/presentation/service/e2e/httpapi/`](../../../../../source/service/presentation/service/e2e/httpapi/).

**L1** — at least one happy-path (2xx) hit. **L2–L5** — **L2** transport/auth (e.g. `401`); **L3** org scope / isolation (e.g. `400`/`403`); **L4** validation/domain (e.g. `400`/`404`); **L5** boundary (pagination, empty lists). See [`e2e-integration-tests.md`](e2e-integration-tests.md) for layout and how to run.

**OpenAPI:** [`source/service/adapters/httpapi/platform/docs/openapi.yaml`](../../../../../source/service/adapters/httpapi/platform/docs/openapi.yaml) (prefer over `legacy/src/presentation/api/docs/openapi.yaml` for the current service).

| ID | Method | Path | L1 (happy path) | Notes / L2–L5 |
|----|--------|------|-----------------|---------------|
| 1 | `GET` | `/healthz` | `health/health_test.go` `TestHTTPAPI_Healthz` | — |
| 2 | `POST` | `/v1/auth/signup` | — | Optional route; skipped unless `INTERNAL__AUTH__SIGNUP_ENABLED=true` |
| 3 | `POST` | `/v1/auth/login` | — | Optional route; skipped unless `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED=true` |
| 3a | `POST` | `/v1/auth/otp` | — | No dedicated L1 test |
| 3b | `POST` | `/v1/auth/otp/verify` | — | No dedicated L1 test |
| 4 | `POST` | `/v1/auth/refresh` | `auth/auth_test.go` `TestHTTPAPI_Auth_L4_Refresh*` (no signup) | L4 invalid/missing token |
| 5 | `POST` | `/v1/auth/logout` | — | L2 missing/malformed `Authorization` (no signup-dependent L1) |
| 5b | `GET` | `/v1/me/organizations` | — | Skipped (depended on signup) |
| 6 | `POST` | `/v1/projects` | `projects/projects_repos_directives_test.go` `TestHTTPAPI_Projects_L1_CreateListGetDelete`; helpers elsewhere | L4 `TestHTTPAPI_Projects_L4_CreateMissingName` |
| 7 | `GET` | `/v1/projects` | List in L1; `TestHTTPAPI_Projects_L5_ListPagination`; `security/middleware_test.go`; `security/pagination_test.go` | L3 org; L5 pagination |
| 8 | `GET` | `/v1/projects/{projectId}` | `TestHTTPAPI_Projects_L1_CreateListGetDelete` | L4 `TestHTTPAPI_Projects_L4_GetUnknownProjectID` |
| 9 | `DELETE` | `/v1/projects/{projectId}` | `TestHTTPAPI_Projects_L1_CreateListGetDelete` | — |
| 10 | `POST` | `/v1/projects/{projectId}/repositories` | `TestHTTPAPI_Projects_L1_Repositories` | — |
| 11 | `GET` | `/v1/projects/{projectId}/repositories` | `TestHTTPAPI_Projects_L1_Repositories`; `TestHTTPAPI_Projects_L5_RepositoriesListPagination` | L5 |
| 12 | `DELETE` | `/v1/projects/{projectId}/repositories` | `TestHTTPAPI_Projects_L1_Repositories` | — |
| 13 | `POST` | `/v1/projects/{projectId}/directives` | `TestHTTPAPI_Projects_L1_Directives`; `directives_negative_test.go` | L4 in `directives_negative_test.go` |
| 14 | `GET` | `/v1/projects/{projectId}/directives` | `TestHTTPAPI_Projects_L1_Directives`; `TestHTTPAPI_Projects_L5_DirectivesListPagination` | L4/L5 |
| 15 | `DELETE` | `/v1/projects/{projectId}/directives/{directiveId}` | `TestHTTPAPI_Projects_L1_Directives` | L4 `TestHTTPAPI_Projects_L4_RemoveDirectiveUnknownID` |
| 16 | `GET` | `/v1/projects/{projectId}/ticket-trackers` | `trackers/trackers_test.go`; helpers in `tickets`, `security/pagination_test.go` | L5 `TestHTTPAPI_Trackers_L5_ListPagination` |
| 17 | `GET` | `/v1/ticket-trackers/{ticketTrackerId}` | `trackers/trackers_test.go` `TestHTTPAPI_Trackers_L1_ListAndGet` | L4 `TestHTTPAPI_Trackers_L4_GetUnknownID` |
| 18 | `DELETE` | `/v1/ticket-trackers/{ticketTrackerId}` | `trackers/trackers_test.go` `TestHTTPAPI_Trackers_L1_DeleteTracker_Isolated` | L4 `TestHTTPAPI_Trackers_L4_DeleteUnknownID` |
| 18b | `GET` | `/v1/board` | `tickets/board_test.go` `TestHTTPAPI_Board_L1_AggregatesTicketsAndMembers` | L5 `TestHTTPAPI_Board_L5_ProjectFilter`; per-project read access filtered in use case |
| 19 | `POST` | `/v1/ticket-trackers/{ticketTrackerId}/tickets` | `tickets/tickets_test.go` `TestHTTPAPI_Tickets_L1_CRUDListTransitionDelete`; L4 create | — |
| 20 | `GET` | `/v1/ticket-trackers/{ticketTrackerId}/tickets` | Same; `TestHTTPAPI_Tickets_L5_ListPagination`; `security/pagination_test.go` | L5 |
| 21 | `GET` | `/v1/tickets/{ticketId}` | `tickets_test.go`; `transitions_extended_test.go` | L4 `TestHTTPAPI_Tickets_L4_GetUnknownID` |
| 22 | `PATCH` | `/v1/tickets/{ticketId}` | `TestHTTPAPI_Tickets_L1_CRUDListTransitionDelete` | — |
| 23 | `DELETE` | `/v1/tickets/{ticketId}` | `TestHTTPAPI_Tickets_L1_CRUDListTransitionDelete` | — |
| 24 | `POST` | `/v1/tickets/{ticketId}/transition` | `TestHTTPAPI_Tickets_L1_...`; `transitions_extended_test.go` | L4 in `tickets_test.go` |
| 25 | `POST` | `/v1/tickets/{ticketId}/labels` | `labels/labels_test.go` | L4 |
| 26 | `GET` | `/v1/tickets/{ticketId}/labels` | `labels/labels_test.go` | — |
| 27 | `DELETE` | `/v1/tickets/{ticketId}/labels` | `labels/labels_test.go` | — |
| 28 | `POST` | `/v1/tickets/{ticketId}/relations` | `relations/relations_test.go` | L4 |
| 29 | `GET` | `/v1/tickets/{ticketId}/relations` | `relations/relations_test.go` | — |
| 30 | `DELETE` | `/v1/tickets/{ticketId}/relations/{relationId}` | `relations/relations_test.go` | — |
| 31 | `POST` | `/v1/tickets/{ticketId}/threads` | `threads_messages_test.go` | L4 |
| 32 | `GET` | `/v1/tickets/{ticketId}/threads` | `threads_messages_test.go` | — |
| 33 | `POST` | `/v1/threads/{threadId}/messages` | `threads_messages_test.go` | L4 |
| 34 | `GET` | `/v1/threads/{threadId}/messages` | `threads_messages_test.go` | — |
| 35 | `POST` | `/v1/projects/{projectId}/sessions` | `sessions/sessions_test.go` `TestHTTPAPI_Sessions_L1_CreateListGetMessagesTransition` | Requires `INTERNAL__SESSIONS__ENABLED` |
| 36 | `GET` | `/v1/projects/{projectId}/sessions` | Same | — |
| 37 | `GET` | `/v1/sessions/{ticketId}` | Same | — |
| 38 | `GET` | `/v1/sessions/{ticketId}/messages` | Same (empty list on create) | — |
| 39 | `POST` | `/v1/sessions/{ticketId}/messages` | — | L4 missing `Accept: text/event-stream` in same test; no L1 SSE stream yet |
| 40 | `POST` | `/v1/sessions/{ticketId}/transition` | Same (`CANCELLED`) | — |


## Gaps / follow-ups

- **Password auth routes:** opt-in via `INTERNAL__AUTH__SIGNUP_ENABLED` / `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED` — see [otp-only-production](../../flows/auth/otp-only-production.md).
- **Interactive session send (SSE):** L1 happy-path stream not covered yet (agent/LLM/environment).
- **OpenAPI drift:** if `platform/docs/openapi.yaml` diverges from handlers, update the spec or code and refresh this matrix.
