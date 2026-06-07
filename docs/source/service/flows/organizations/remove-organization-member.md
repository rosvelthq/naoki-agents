# DELETE /v1/organizations/members/{accountId}

Removes an account from the organization and revokes all of that account's project memberships in the org. Lists members first via [list-organization-members.md](./list-organization-members.md); the add counterpart is [invite-organization-member.md](./invite-organization-member.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("members", "remove")` → `Handler.RemoveMember`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `accountId` |
| Body | none |

## Handler (`RemoveMember`)

1. Org ID + path `accountId`.
2. `removeMember.Execute`.
3. Error → `400`; success → `204 No Content` (empty body).

## Use case (`removeorganizationmember.UseCase.Execute`)

1. Require org and account IDs.
2. `orgs.GetMember` — nil → not found.
3. If member is owner: `orgs.CountOwners` — reject when `owners <= 1` (`"cannot remove the last owner"`).
4. Transaction:
   - `prjMembers.RemoveByOrganization(orgID, accountID)` — drop all project memberships in org.
   - `orgs.RemoveMember(orgID, accountID)` — delete org membership row.
5. Commit.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.GetMember` | `get_member.go` | target lookup |
| `OrganizationRepository.CountOwners` | `count_owners.go` | last-owner guard |
| `OrganizationRepository.RemoveMember` | `remove_member.go` | delete org membership |
| `ProjectMemberRepository.RemoveByOrganization` | project member PostgreSQL adapter | cascade project rows |
| `TxManager.Begin` | bootstrap | atomic revoke |

## Effects

- Deleted `org_members` row.
- Deleted related `project_members` rows for that account in the org.
- No job enqueue.

## Response

| Status | Body |
|--------|------|
| `204` | empty |
| `400` | not found / last owner |
| `403` | forbidden |

## Code index

- Handler: `handlers/organizations/remove_member.go`
- Use case: `core/application/usecases/organizations/resources/members/remove/remove_member_execute.go`
