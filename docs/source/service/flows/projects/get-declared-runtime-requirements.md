# GET /v1/projects/{projectId}/declared_requirements

Aggregates env keys declared in linked repositories (virtual NAOKIFILE + optionally VCS tree / ticket exec branch), then diffs them against configured `wsp_variables` per repo. Used by the workbench to show gaps before boot. Variables CRUD: [list-project-variables.md](./list-project-variables.md).

Response field names still say `envs` / `configured_envs` / `configured_secrets` / `missing_envs` for API stability: `configured_secrets` lists variable **names** with `sensitive=true`; there is no separate secrets table.

This route calls `projects.Service.AggregateDeclared` from the handler (not a thin use-case wrapper).

## Route availability

Inside `if projectRuntimeH != nil` with `requirePrjPerm("project", "read")`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePrjPerm("project", "read")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |
| Query | `ticket_id` (optional) — also unions declare sources from exec branch `naoki/exec/{ticket_id}/1` |

## Service (`AggregateDeclared`)

`source/service/core/application/services/projects/projects_service.go`:

1. Load project; missing → `project.ErrNotFound` → **404**
2. `links.ListByProjectWithRepo`
3. For each link: merge keys from virtual NAOKIFILE + default branch tree (+ ticket exec ref when `ticket_id` set)
4. `vars.ListByRepo` per link → configured names; sensitive names also populate `configured_secrets`
5. `missing_envs` = declared names absent for at least one declaring repo’s configured set

## Effects

Read-only; no enqueue.

## Code index

| Handler | `handlers/projectruntime/` (declared requirements) |
| Service | `source/service/core/application/services/projects/projects_service.go` |
| Store | `adapters/repositories/projectvariables/postgresql` → `wsp_variables` |
