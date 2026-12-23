# GET /v1/projects/roles

Catalog of project-level role definitions and their permissions. Roles are assigned when adding members via [add-project-member.md](../projects/add-project-member.md) and updating members via [update-project-member.md](../projects/update-project-member.md).

## Wire

On the protected mux (auth only, no org scope):

```go
protected.HandleFunc("GET /v1/projects/roles", rolesH.ListProjectRoles)
mux.Handle("/v1/", middleware.Recovery()(authMw(protected)))
```

`middleware.Recovery()` → `authMw` → `ListProjectRoles`. No `orgMw`, no `requirePrjPerm`.

`source/service/presentation/service/internal/bootstrap/mux.go`: `rolesHandler := platform.NewRolesHandler(uc.ListOrgRoles, uc.ListProjectRoles)`.

Bootstrap: `listPrjRoles := listprojectroles.NewUseCase(prjRoles)` with `prjrolerepository/postgresql`.

## Request

- `Authorization: Bearer <accessToken>` required.
- No path parameters, query, or body.

## Handler (`ListProjectRoles`)

`handlers/roles/list_prj_roles.go`:

1. `h.listPrjRoles.Execute(ctx, listprojectroles.Command{})` — empty command.
2. Error → `500`.
3. Map `resp.Roles` through `toProjectRoleDTOs` (role metadata + permission DTOs).
4. `200` + `{ "roles": [...] }`.

## Use case — `projects/roles/list`

`usecases/projects/resources/roles/list/list_roles_execute.go`:

1. `prjRoles.ListRoles(ctx)` — all rows from `prj_roles`.
2. For each role: `prjRoles.GetPermissions(ctx, role.ID)` — join `prj_permissions` / `prj_role_permissions`.
3. Assemble `RoleWithPermissions` slice.

## Adapters

| Method | File |
|--------|------|
| `ListRoles` | `adapters/repositories/prjrolerepository/postgresql/list_roles.go` |
| `GetPermissions` | `adapters/repositories/prjrolerepository/postgresql/get_permissions.go` |

## Effects

Read-only Postgres. No jobs.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "roles": [{ "id", "name", "description", "permissions": [{ "id", "resource", "action", "description" }] }] }` |
| `401` | Missing/invalid bearer (middleware) |
| `500` | List or permission query failure |

## Code index

| Piece | Path |
|-------|------|
| Route | `source/service/adapters/httpapi/platform/routes.go` |
| Handler | `source/service/adapters/httpapi/platform/handlers/roles/list_prj_roles.go` |
| DTO mapping | `source/service/adapters/httpapi/platform/handlers/roles/dto.go` |
| UC | `source/service/core/application/usecases/projects/resources/roles/list/list_roles_usecase.go` |
| Handler wiring | `source/service/adapters/httpapi/platform/handlers/roles/handler.go`, `platform.go` — `NewRolesHandler` |
