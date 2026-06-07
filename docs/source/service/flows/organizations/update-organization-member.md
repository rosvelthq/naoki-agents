# PATCH /v1/organizations/members/{accountId}

Updates a member's owner flag and/or org role within the current organization. Members are listed via [list-organization-members.md](./list-organization-members.md); available roles via [list-organization-roles.md](./list-organization-roles.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("members", "change_role")` → `Handler.UpdateMember`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `accountId` — target member account UUID |
| Body JSON | `isOrganizationOwner` (optional bool), `roleId` (optional string) |

At least one field should be sent for a meaningful update; use case enforces owner/role invariants.

## Handler (`UpdateMember`)

1. `orgID` from context; `accountId` from `r.PathValue("accountId")`.
2. Decode `UpdateMemberRequest`.
3. `updateMember.Execute` with org, account, `RoleID`, `IsOrganizationOwner` pointers.
4. Error → `400`; success → `200` + `MemberDTO`.

## Use case (`updateorganizationmember.UseCase.Execute`)

1. Require `OrganizationID` and `AccountID`.
2. `orgs.GetMember` — nil → `"member not found"`.
3. If `IsOrganizationOwner` set to `true`: set owner, clear `RoleID`.
4. If set to `false`: require a role (`cmd.RoleID` or existing `member.RoleID`); `orgs.CountOwners` — cannot demote last owner.
5. If `RoleID` provided: assign to member.
6. `orgs.UpdateMember` persist.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrganizationRepository.GetMember` | `get_member.go` | load row |
| `OrganizationRepository.CountOwners` | `count_owners.go` | last-owner guard |
| `OrganizationRepository.UpdateMember` | `update_member.go` | `UPDATE org_members` |

## Effects

Single membership row updated (owner flag, `role_id`).

## Response

| Status | Body |
|--------|------|
| `200` | `MemberDTO` |
| `400` | not found, last owner, missing role on demotion |
| `403` | forbidden |

## Code index

- Handler: `handlers/organizations/update_member.go`
- Use case: `core/application/usecases/organizations/resources/members/update/update_member_execute.go`
