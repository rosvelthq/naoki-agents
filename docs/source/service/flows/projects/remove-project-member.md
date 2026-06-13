# DELETE /v1/projects/{projectId}/members/{accountId}

Removes a project membership (account no longer has project-scoped access). List members first via [list-project-members.md](./list-project-members.md); the add counterpart is [add-project-member.md](./add-project-member.md).

## Entry

Project admin revokes a collaborator from one project without removing them from the organization.

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("members", "manage")` — `CanInProject(..., "members", "manage")`

Route: `routes.go` — `requirePrjPerm("members", "manage")(prjMembersH.RemoveMember)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId`, `accountId` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

Note: use case does not receive `OrganizationID`; project scope is enforced by RBAC middleware on the path `projectId`.

## Handler (`projectmembers.Handler.RemoveMember`)

`handlers/projectmembers/remove.go`:

1. `h.removePM.Execute(ctx, removeprojectmember.Command{ ProjectID, AccountID })`
2. Any error → **400** with message text
3. Success → **204** No Content

## Use case (`removeprojectmember.UseCase.Execute`)

`usecases/projects/resources/members/remove/remove_member_execute.go`:

1. `cmd.ProjectID == "" || cmd.AccountID == ""` → `project id and account id are required` → **400**
2. `prjMembers.Remove(ctx, projectID, accountID)`
   - Error → `remove project member: %w` → **400**
   - Postgres adapter does not check `RowsAffected` — delete of non-member still succeeds → **204**

## Adapters

| Port | Method | Implementation |
|------|--------|----------------|
| `output.ProjectMemberRepository` | `Remove` | `projectmemberrepository/postgresql/remove.go` — `DELETE FROM prj_members WHERE project_id = $1 AND account_id = $2` |

Bootstrap: `removeprojectmember.NewUseCase(prjMembers)`.

## Effects

Deletes row from `prj_members` when present.

## Response

- **204** No Content (including when membership row did not exist)
- **400** empty path ids or repository error
- **401** / **403** middleware

## Code index

| Layer | Path |
|-------|------|
| Route | `adapters/httpapi/platform/routes.go` |
| Handler | `handlers/projectmembers/remove.go` |
| Use case | `usecases/projects/resources/members/remove/remove_member_usecase.go` |
| Repo | `adapters/repositories/projectmemberrepository/postgresql/remove.go` |
