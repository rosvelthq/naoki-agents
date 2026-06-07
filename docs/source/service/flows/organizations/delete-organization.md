# DELETE /v1/organizations

Soft-deletes the current organization. Created via [create-organization.md](./create-organization.md); deletion proceeds even when active projects exist and the API may return a warning.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("organization", "delete")` → `Handler.DeleteOrganization`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`DeleteOrganization`)

1. Org ID from context.
2. `deleteOrg.Execute` with `deleteorganization.Command{OrganizationID}`.
3. Error → `400`.
4. Success → `200` + `OrganizationWithWarningDTO` (may include `warning` only).

## Use case (`deleteorganization.UseCase.Execute`)

1. Validate `OrganizationID`.
2. `orgs.GetByID` — nil → not found error.
3. `orgs.HasActiveProjects` — boolean for warning only (does not block delete).
4. `orgs.Delete` — soft delete (`deleted_at`).
5. If `hasProjects` → `Warning: "organization has active projects"`.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.GetByID` | `get_by_id.go` | existence check |
| `OrganizationRepository.HasActiveProjects` | `has_active_projects.go` | project count guard for warning |
| `OrganizationRepository.Delete` | `delete.go` | `UPDATE … SET deleted_at = now()` |

## Effects

- `org_organizations.deleted_at` set (soft delete).
- No cascade documented in this use case.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "warning": "organization has active projects" }` or `{ "warning": "" }` / omitted |
| `400` | not found / validation |
| `403` | forbidden |

## Code index

- Handler: `handlers/organizations/delete.go`
- Use case: `core/application/usecases/organizations/resources/organizations/delete/delete_organization_execute.go`
