# GET /v1/projects/{projectId}/members

Lists all project-level role assignments for a project. Handler lives in the `projectmembers` package. Members are added via [add-project-member.md](./add-project-member.md), updated via [update-project-member.md](./update-project-member.md), and removed via [remove-project-member.md](./remove-project-member.md).

## HTTP chain

1. `middleware.Recovery()` → `authMw` → `orgMw`
2. `requirePrjPerm("members", "manage")` — project permission `members` + action `manage` (same gate for list/add/update/remove)

Route: `routes.go` — `requirePrjPerm("members", "manage")(prjMembersH.ListMembers)`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

Note: handler does **not** pass `organizationID` into the use case—only `ProjectID`.

## Handler (`projectmembers.Handler.ListMembers`)

`handlers/projectmembers/list.go`:

1. `projectID := r.PathValue("projectId")`
2. `h.listPM.Execute(ctx, listprojectmembers.Command{ ProjectID: projectID })`
3. Map each member → `MemberDTO` (`id`, `projectId`, `accountId`, `roleId`)
4. `200` `{ "members": [...] }`

Errors → **400** (including empty project id from use case).

## Use case (`listprojectmembers.UseCase.Execute`)

`usecases/projects/resources/members/list/list_members_execute.go`:

1. Validate `cmd.ProjectID != ""`
2. `uc.prjMembers.List(ctx, cmd.ProjectID)` → `output.ProjectMemberRepository`
3. Return `Response{Members}`

## Adapters

- `prjMembers := projectmemberrepo.NewRepository(pg)` in bootstrap
- `listPrjMembers := listprojectmembers.NewUseCase(prjMembers)`

## Effects

Read-only on project membership table.

## Response

- **200** `{ "members": [{ "id", "projectId", "accountId", "roleId" }] }`
- **400** validation/repo errors
- **403** / **404** from `requirePrjPerm` when project missing or forbidden

## Code index

| Layer | Path |
|-------|------|
| Route | `routes.go` |
| Handler | `handlers/projectmembers/list.go` |
| DTO | `handlers/projectmembers/dto.go` |
| Use case | `usecases/projects/resources/members/list/list_members_usecase.go` |
| Wire | `platform.NewProjectMembersHandler` in `source/service/presentation/service/internal/bootstrap/mux.go` |
