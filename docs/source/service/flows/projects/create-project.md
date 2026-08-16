# POST /v1/projects

Creates a new project in the current organization and provisions a default internal ticket tracker for it. The client supplies a display name; the API returns the new project id, name, and the tracker alias created alongside the project. Created projects are discoverable via [list-projects.md](./list-projects.md) and inspectable via [get-project.md](./get-project.md).

## HTTP chain

Incoming requests hit the root mux, then the protected subtree:

1. `middleware.Recovery()` — panic → JSON 500 (`routes.go` registers `mux.Handle("/v1/", middleware.Recovery()(authMw(protected)))`).
2. `authMw` (`platform.AuthMiddleware` → `middleware.Auth`) — requires `Authorization: Bearer <token>`, validates via `output.AuthProvider.ValidateToken`, stores account in context.
3. `orgMw` (`platform.OrganizationMiddleware` → `middleware.Organization`) — requires `X-Organization-Id` (UUID), verifies `orgs.IsMember(account, orgID)`, stores org id in context.
4. Route handler: `requirePerm("projects", "create")` (`middleware.RequirePermission`) — `enforcer.Can(accountID, orgID, "projects", "create")`; forbidden → 403.

This route is **not** public. Project-scoped `requirePrjPerm` does not run here (no `{projectId}` yet).

Registration: `orgProtected.HandleFunc("POST /v1/projects", requirePerm("projects", "create")(projectsH.CreateProject))` in `source/service/adapters/httpapi/platform/routes.go`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Authorization: Bearer …`, `X-Organization-Id: <uuid>` |
| Body | JSON `CreateProjectRequest`: `{ "name": string }` (`handlers/projects/dto.go`) |
| Validation | `httputil.DecodeBody`; empty `name` → 400 `"name is required"` (`create_project.go`) |

## Handler (`projects.Handler.CreateProject`)

Wiring: `platform.NewProjectsHandler` → `projects.NewHandler` with `*createproject.UseCase` (`platform.go`, `handler.go`).

Steps in `create_project.go`:

1. Decode body into `CreateProjectRequest`.
2. Reject empty name.
3. `uc.Execute(ctx, createproject.Command{Name: req.Name})` — organization from request scope (`CurrentOrganization`).
4. On error → `usecasehttperr.WriteUseCaseError` (402 plan limit, 400 empty org, 500 otherwise).
5. On success → `201` JSON `CreateProjectResponse` (`id`, `name`, `trackerAlias`).

## Use case (`createproject.UseCase.Execute`)

File: `source/service/core/application/usecases/projects/resources/projects/create/create_project_execute.go`.

1. Build `project.Project{Name}`.
2. Read organization ID from `CurrentOrganization`; empty → `orgcommand.ErrOrganizationIDRequired`.
3. `EntitlementsService.Check` with `FeatureProjects`, requested 1, empty subject. Limit reached → **402**; no project row is written.
4. `h.projects.Create(ctx, p)` → `output.ProjectRepository` returns new `projectID`.
5. Build `tickettracker.TicketTracker` with `ProjectID`, `Name: cmd.Name + " Tickets"`, `Alias: cmd.Name`, `Integration: IntegrationInternal`.
6. `h.trackers.Create(ctx, tracker)` → `output.TicketTrackerRepository`.
7. Return `Response{ID, Name, TrackerAlias}`.

Repository failures wrap and surface as handler 500.

## Adapters (bootstrap)

`bootstrap.Bootstrap` (`presentation/service/internal/bootstrap/bootstrap.go`):

- `projects := projectrepo.NewRepository(pg)` → `adapters/repositories/projectrepository/postgresql`
- `trackers := trackerrepo.NewRepository(pg)`
- `cp := createproject.NewUseCase(projects, trackers)`

## Effects

- Inserts project row (org-scoped).
- Inserts default ticket tracker linked to the project.
- No jobs enqueued on this path.

## Response

- **201** `{ "id", "name", "trackerAlias" }`
- **400** invalid/missing body or empty name
- **402** `{ "error": "plan limit reached", "code": "plan_limit_reached", "feature": "projects", "limit", "current" }`
- **500** repository / unexpected use-case errors
- **401** / **403** / **400** from middleware (auth, permission, org header)

## Code index

| Layer | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/projects/create_project.go` |
| DTO | `source/service/adapters/httpapi/platform/handlers/projects/dto.go` |
| Use case | `source/service/core/application/usecases/projects/resources/projects/create/create_project_usecase.go` |
| Port | `source/service/core/ports/output/projectregistry.go` |
| Repo | `source/service/adapters/repositories/projectrepository/postgresql/` |
| Bootstrap | `source/service/presentation/service/internal/bootstrap/bootstrap.go` |
| Main wire | `source/service/presentation/service/main.go` |
