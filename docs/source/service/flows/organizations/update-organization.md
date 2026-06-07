# PATCH /v1/organizations

Renames the current organization (`X-Organization-Id`). Created via [create-organization.md](./create-organization.md); current state readable via [get-current-organization.md](./get-current-organization.md). Namespace is not mutable via this endpoint.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("organization", "update")` → `Handler.UpdateOrganization`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body JSON | `name` (required, non-empty after trim) |

Decode failure → `400`.

## Handler (`UpdateOrganization`)

1. Org ID from context.
2. Decode `UpdateOrganizationRequest`.
3. `updateOrg.Execute` with `{OrganizationID, Name}`.
4. Error → `400`; success → `200` + `OrganizationDTO`.

## Use case (`updateorganization.UseCase.Execute`)

1. Validate `OrganizationID` and non-blank `Name` (trimmed).
2. `orgs.GetByID` — missing → `"organization not found"`.
3. Set `org.Name`, `orgs.Update` persists change.
4. Return updated org.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.GetByID` | `…/get_by_id.go` | load current row |
| `OrganizationRepository.Update` | `…/update.go` | `UPDATE org_organizations SET name` |

## Effects

One `UPDATE` on `org_organizations` (`name`, `updated_at`).

## Response

| Status | Body |
|--------|------|
| `200` | `OrganizationDTO` |
| `400` | validation / not found |
| `403` | permission denied |

## Code index

- Route: `routes.go`
- Handler: `handlers/organizations/update.go`
- Use case: `core/application/usecases/organizations/resources/organizations/update/update_organization_execute.go`
