# POST /v1/projects/{projectId}/directives

Upserts one or more NAOKI directives on a project. Each item uses a `ref` string (`kind:name` or bare kind) plus `content`. Added directives are visible via [list-project-directives.md](./list-project-directives.md) and removable via [remove-project-directive.md](./remove-project-directive.md).

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("project", "update")`.

Route: `routes.go` — `projectsH.AddDirectives`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Body | `{ "directives": [{ "ref": string, "content": string }] }` |
| Ref parsing | `parseDirectiveRef` in `handler.go`: `strings.SplitN(ref, ":", 2)` → kind + name; handler uppercases kind via `project.DirectiveKind(strings.ToUpper(kind))` |

## Handler (`projects.Handler.AddDirectives`)

`add_directives.go`:

1. Decode `AddDirectivesRequest`
2. Map DTOs → `[]adddirectives.DirectiveRef{Kind, Name, Content}`
3. `h.addDirectives.Execute(ctx, Command{ OrganizationID, ProjectID, Directives })`
4. **400** on error; **200** `DirectivesResponse` via `toDirectivesResponse`

## Use case (`adddirectives.UseCase.Execute`)

`usecases/projects/directives/add/use_case.go`:

1. `h.projects.GetByID(ctx, orgID, projectID)` — nil → not found error
2. Build `[]project.Directive` with `ProjectID` set
3. `h.projects.UpsertDirectives(ctx, directives)` — persists and fills ids on entities
4. Return directive items with id/kind/name/content

## Adapters

- `ProjectRepository.GetByID`, `UpsertDirectives` on postgres project repo

## Effects

Writes/updates rows in project directives storage (upsert semantics in repository).

## Response

- **200** `{ "directives": [...] }`
- **400** decode/validation/use-case errors
- **403** / **404** from project permission middleware

## Code index

| Handler | `handlers/projects/add_directives.go` |
| Ref helper | `handlers/projects/handler.go` (`parseDirectiveRef`) |
| Use case | `usecases/projects/directives/add/use_case.go` |
