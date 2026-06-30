# GET /v1/organizations/roles

Lists all organization-level RBAC role definitions with their permissions. Roles are assigned when inviting a member via [invite-organization-member.md](./invite-organization-member.md) or updating via [update-organization-member.md](./update-organization-member.md). Read-only catalog for invite UI and admin tooling.

Handler lives in `handlers/roles/` but the route is listed under the `organizations` module in [README.md](../README.md).

## HTTP chain

`Recovery` → `authMw` → `rolesH.ListOrgRoles`

Not applied: `orgMw`, `requirePerm` (auth-only `protected` mux — no organization header).

Any authenticated member can call this; it is not scoped to a single org.

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization: Bearer …` |
| Body | none |

## Handler (`roles.Handler.ListOrgRoles`)

1. `listOrgRoles.Execute` with empty `listorganizationroles.Command{}`.
2. Error → `500`.
3. Map `resp.Roles` through `toOrgRoleDTOs` → `200` + `ListOrgRolesResponse`.

## Use case (`listorganizationroles.UseCase.Execute`)

1. `orgRoles.ListRoles` — all org roles.
2. For each role: `orgRoles.GetPermissions(ctx, role.ID)`.
3. Return `[]RoleWithPermissions`.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrgRoleRepository.ListRoles` | `orgrolerepository/postgresql/list_roles.go` | roles from seed tables |
| `OrgRoleRepository.GetPermissions` | `…/get_permissions.go` | permissions per role |

## Effects

Read-only.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "roles": [{ "id", "name", "description", "permissions": [{ "id", "resource", "action", "description" }] }] }` |
| `401` | auth failure |
| `500` | repository error |

## Code index

- Route: `routes.go` (`protected.HandleFunc`, `rolesH.ListOrgRoles`)
- Handler: `handlers/roles/list_org_roles.go`, `dto.go`
- Use case: `core/application/usecases/organizations/resources/roles/list/list_roles_execute.go`
- Wiring: `bootstrap.go` (`listOrgRoles`), `NewRolesHandler`
