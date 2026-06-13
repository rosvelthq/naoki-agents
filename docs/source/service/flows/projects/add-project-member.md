# POST /v1/projects/{projectId}/members

Adds an organization account to a project with a project role. Default role name is `member` when omitted. Members are visible via [list-project-members.md](./list-project-members.md), updatable via [update-project-member.md](./update-project-member.md), and removable via [remove-project-member.md](./remove-project-member.md).

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("members", "manage")`.

Route: `routes.go` — `prjMembersH.AddMember`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Body | `{ "accountId": string, "roleName": string (optional) }` (`AddMemberRequest`) |
| Validation | `httputil.DecodeBody`; decode failure → 400 |

## Handler (`projectmembers.Handler.AddMember`)

`handlers/projectmembers/add.go`:

1. Decode `AddMemberRequest`
2. `h.addPM.Execute(ctx, addprojectmember.Command{ ProjectID, AccountID, RoleName })`
3. Error → **400**
4. Success → **201** single `MemberDTO`

## Use case (`addprojectmember.UseCase.Execute`)

`usecases/projects/resources/members/add/add_member_execute.go`:

1. Require non-empty `projectID` and `accountID`
2. `uc.projects.GetOrgIDByProjectID(ctx, projectID)` — empty org → `"project not found"`
3. `uc.orgs.IsMember(ctx, accountID, orgID)` — false → `"account is not a member of the organization"`
4. Default `roleName` to `"member"` if empty
5. `uc.prjRoles.GetRoleByName(ctx, roleName)` — nil → `"unknown role: …"`
6. Build `project.Member{ProjectID, AccountID, RoleID}`
7. `uc.prjMembers.Add(ctx, m)`

Dependencies wired in bootstrap: `addprojectmember.NewUseCase(prjMembers, prjRoles, organizations, projects)`.

## Adapters

| Port | Repo |
|------|------|
| `ProjectMemberRepository` | `projectmemberrepo/postgresql` |
| `ProjectRoleRepository` | `prjrolerepo/postgresql` |
| `OrganizationRepository` | `orgrepo/postgresql` |
| `projectOrgLookup` (GetOrgIDByProjectID) | `projectrepository/postgresql` |

## Effects

Inserts project membership row linking account to role.

## Response

- **201** member object
- **400** validation, unknown role, non-org-member account, repo errors

## Code index

| Layer | Path |
|-------|------|
| Handler | `handlers/projectmembers/add.go` |
| Use case | `usecases/projects/resources/members/add/add_member_usecase.go` |
