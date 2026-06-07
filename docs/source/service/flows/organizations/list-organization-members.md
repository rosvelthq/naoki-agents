# GET /v1/organizations/members

Lists all members of the organization in `X-Organization-Id`. Members are added via [invite-organization-member.md](./invite-organization-member.md) and removed via [remove-organization-member.md](./remove-organization-member.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("members", "read")` → `Handler.ListMembers`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`ListMembers`)

1. Org ID from context.
2. `listMembers.Execute` with `listorganizationmembers.Command{OrganizationID}`.
3. Error → `400`.
4. Map each `organization.Member` → `MemberDTO`; `200` + `{ "members": [...] }`.

## Use case (`listorganizationmembers.UseCase.Execute`)

1. Reject empty `OrganizationID`.
2. `orgs.ListMembers(ctx, organizationID)` → slice of members.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.ListMembers` | `organizationrepository/postgresql/list_members.go` | join/query `org_members` |

## Effects

Read-only.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "members": [{ "id", "accountId", "organizationId", "isOrganizationOwner", "roleId?", "status" }] }` |
| `400` | use-case error |
| `403` | forbidden |

Member `status` values include `ACTIVE`, `INVITED`, `DISABLED` (domain).

## Code index

- Handler: `handlers/organizations/list_members.go`
- Use case: `core/application/usecases/organizations/resources/members/list/list_members_execute.go`
