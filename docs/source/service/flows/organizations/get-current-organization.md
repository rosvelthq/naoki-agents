# GET /v1/organizations

Returns the organization identified by `X-Organization-Id` (current organization context). Organizations are created via [create-organization.md](./create-organization.md) and discovered via [list-my-organizations.md](../auth/list-my-organizations.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` (`middleware.Organization`) → `requirePerm("organization", "read")` → `Handler.GetOrganization`

`orgMw` requires `X-Organization-Id` (UUID), verifies `orgs.IsMember(accountID, orgID)`, then `authctx.WithOrganizationID`.

`requirePerm` calls `PermissionEnforcer.Can` for resource `organization`, action `read`. Owners bypass RBAC; non-owners need a role permission match.

Mounted via `protected.Handle("/v1/organizations", orgMw(orgProtected))` — exact path `GET /v1/organizations` is on `orgProtected`.

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization: Bearer …`, `X-Organization-Id: <uuid>` (required) |
| Body | none |

## Handler (`GetOrganization`)

1. `authctx.OrganizationIDFromContext` → `orgID`.
2. `getOrg.Execute` with `getorganization.Command{OrganizationID: orgID}`.
3. Error → `404`.
4. Success → `200` + `OrganizationDTO`.

## Use case (`getorganization.UseCase.Execute`)

1. Reject empty `OrganizationID`.
2. `orgs.GetByID` → load organization.
3. Nil org → error `"organization not found"`.
4. Return `Response{Organization: *org}`.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.GetByID` | `organizationrepository/postgresql/get_by_id.go` | `SELECT` from `org_organizations` (non-deleted) |
| `OrganizationRepository.IsMember` | `…/is_member.go` | membership check (middleware) |
| `PermissionEnforcer.Can` | `permissionenforcer/enforcer.go` | RBAC gate |

## Effects

Read-only; no DB writes.

## Response

| Status | Body |
|--------|------|
| `200` | `OrganizationDTO` |
| `400` | missing/invalid org header |
| `401` | auth failure |
| `403` | not a member or forbidden permission |
| `404` | org not found |

## Code index

- Route: `routes.go` (`orgProtected`, `requirePerm`)
- Handler: `handlers/organizations/get.go`
- Use case: `core/application/usecases/organizations/resources/organizations/get/get_organization_execute.go`
- Middleware: `internal/middleware/organization.go`, `permission.go`
