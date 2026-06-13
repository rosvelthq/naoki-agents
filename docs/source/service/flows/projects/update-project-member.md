# PATCH /v1/projects/{projectId}/members/{accountId}

Changes the project role for an existing member. List members first via [list-project-members.md](./list-project-members.md); the add counterpart is [add-project-member.md](./add-project-member.md).

## Entry

Project admin promotes or demotes a member (e.g. `member` → `admin`) without re-inviting them.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("members", "manage")` — `CanInProject(..., "members", "manage")`

Route: `routes.go` — `requirePrjPerm("members", "manage")(prjMembersH.UpdateMember)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `accountId` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | `{ "roleName": string }` (`UpdateMemberRequest`) — required non-empty in use case |
| Decode | failure → **400** `invalid request body: ...` |

## Handler (`projectmembers.Handler.UpdateMember`)

`handlers/projectmembers/update.go`:

1. Path values + decode body
2. `h.updatePM.Execute(ctx, updateprojectmember.Command{ ProjectID, AccountID, RoleName })`
3. Error → **400**
4. Success → **200** `MemberDTO` `{ "id", "projectId", "accountId", "roleId" }` (role name not echoed; client maps `roleId` via roles list if needed)

## Use case (`updateprojectmember.UseCase.Execute`)

`usecases/projects/resources/members/update/update_member_execute.go`:

1. Empty `projectID` or `accountID` → `project id and account id are required` → **400**
2. Empty `roleName` → `role is required` → **400**
3. `prjRoles.GetRoleByName(ctx, cmd.RoleName)`
   - DB error → `get role: %w` → **400**
   - `role == nil` → `unknown role: %s` → **400**
4. `prjMembers.Get(ctx, projectID, accountID)`
   - DB error → `get member: %w` → **400**
   - `member == nil` → `member not found` → **400**
5. Set `member.RoleID = role.ID`; `prjMembers.Update(ctx, *member)`
   - Error → `update project member: %w` → **400**

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectRoleRepository` | `GetRoleByName` | `prjrolerepository/postgresql` — `SELECT ... FROM prj_roles WHERE name = $1` |
| `output.ProjectMemberRepository` | `Get` | `projectmemberrepository/postgresql/get.go` — `prj_members` |
| `output.ProjectMemberRepository` | `Update` | `projectmemberrepository/postgresql/update.go` — sets `role_id`, `updated_at` |

Bootstrap: `updateprojectmember.NewUseCase(prjMembers, prjRoles)`.

## Effects

Updates `prj_members.role_id` for the given account on the project.

## Response

- **200** member object with new `roleId`
- **400** validation, unknown role, member not found, or repository errors
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectmembers/update.go` |
| DTO | `handlers/projectmembers/dto.go` |
| Use case | `usecases/projects/resources/members/update/update_member_usecase.go` |
| Member repo | `adapters/repositories/projectmemberrepository/postgresql/` |
| Role repo | `adapters/repositories/prjrolerepository/postgresql/get_role_by_name.go` |
