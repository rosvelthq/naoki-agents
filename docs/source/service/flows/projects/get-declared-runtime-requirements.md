# GET /v1/projects/{projectId}/declared_requirements

Aggregates env requirements declared in linked repositories' NAOKIFILE `WORKFLOWS.ENVIRONMENT.VARIABLES`, then compares them to configured project envs (listed via [list-project-envs.md](./list-project-envs.md)) and secrets stored in the project vault (listed via [list-project-secrets.md](./list-project-secrets.md)). Used by the workbench to show gaps before running workflows.

v2 NAOKIFILE does not declare secrets inline — `secrets` and `missing_secrets` in the response are always empty; `configured_secrets` lists vault metadata names for operator visibility.

This route calls `declared.Service.AggregateDeclared` directly from the handler—not a thin use-case wrapper under `usecases/projects/`.

## Route availability

Registered inside `if projectRuntimeH != nil` with `requirePrjPerm("project", "read")(projectRuntimeH.DeclaredRequirements)`. Handler is only wired when `deps.ListSecrets != nil` (`main.go`), because `declaredReqsUC` is constructed together with the vault in bootstrap:

```go
declaredReqsUC = declaredreqs.NewService(projects, repoLinks, virtualsNaokifiles, naokifileParser, projectEnvs, projectSecrets)
```

If `DeclaredRequirements` is nil, handler returns **503** `"declared_requirements not configured"`.

## HTTP chain

`middleware.Recovery()` → `authMw` → `orgMw` → `requirePrjPerm("project", "read")`.

## Request

| Part | Detail |
|------|--------|
| Path | `projectId` |

## Handler (`projectruntime.Handler.DeclaredRequirements`)

`handlers/projectruntime/declared.go`:

1. Nil-check `h.declaredRequirements`
2. `h.declaredRequirements.AggregateDeclared(ctx, organizationID, projectId)`
3. `statusFor(err, 500)` — `ErrProjectNotFound` → 404
4. Map `DeclaredView` → `DeclaredRequirementsResponse` (empty slices instead of null for missing-* lists via `nullToEmpty`)

## Service (`projects.service.AggregateDeclared`)

`source/service/core/application/services/projects/service.go`:

1. **`projects.GetByID(orgID, projectID)`** — nil → `projecterrs.ErrProjectNotFound`
2. **`links.ListByProjectWithRepo(ctx, p.ID)`** — `output.VCSRepositoryLinkRepository`
3. For each link:
   - `files.GetByRepoID(repoID)` — `ErrNaokifileNotFound` → skip repo
   - Skip superseded virtual naokifiles (`SupersededAt != nil`)
   - `parser.Parse(vf.Content)` — parse error → skip repo (no fail-fast)
   - Merge `Workflows.Environment.Variables` into aggregates keyed by name, tracking declaring repo ids
4. **`envs.ListByProject(ctx, p.ID)`** — build configured env name list
5. **`vault.ListMetadata(ctx, p.ID)`** — configured secret names (requires non-nil vault in service ctor)
6. Build `DeclaredView`: declared envs with defaults and `declared_by` repo ids; compute `missing_envs` as declared names without a project_env row; secrets/missing_secrets remain empty in v2

`ResolveRuntime` on the same service is used at job execution—not this HTTP route.

## Adapters touched

| Port | Purpose |
|------|---------|
| `ProjectRepository` | Project existence |
| `VCSRepositoryLinkRepository` | Linked repos per project |
| `NaokifileRepository` | Virtual NAOKIFILE content per repo |
| `NaokifileParser` | YAML → WORKFLOWS.ENVIRONMENT (`yamlparser.New()` in bootstrap) |
| `ProjectEnvRepository` | Configured env keys |
| `ProjectSecretVault` | Configured secret metadata |

## Effects

Read-only aggregation; no enqueue. Parse failures on individual repos are silently skipped.

## Response

**200** example shape:

```json
{
  "envs": [{ "name", "default", "declared_by": ["repo-id", ...] }],
  "secrets": [],
  "configured_envs": ["..."],
  "configured_secrets": ["..."],
  "missing_envs": ["..."],
  "missing_secrets": []
}
```

- **503** service not wired
- **404** project not found
- **500** link/list/vault failures (not per-repo parse skips)

## Code index

| Handler | `handlers/projectruntime/declared.go` |
| Service | `core/application/services/projects/service.go` |
| View types | `core/application/services/projects/declared_view.go` |
| Bootstrap | `bootstrap.go` (~773–778) |
