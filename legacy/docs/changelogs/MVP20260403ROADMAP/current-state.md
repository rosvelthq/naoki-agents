# Current State — source/

## source/service — partially implemented

### Real (working code)

| Package | What's there |
|---------|-------------|
| `core/domain/auth/` | Account, Credentials, Session structs |
| `core/domain/project/` | Project, Repository, IssTracker, Directive, Summary structs |
| `core/domain/organization/` | Organization struct |
| `core/ports/output/authprovider.go` | Full interface: Signup, Login, RefreshToken, Logout, ValidateToken |
| `core/ports/output/projectregistry.go` | Full interface: CRUD + repos + trackers + directives |
| `core/ports/output/accountrepository.go` | Create interface |
| `core/ports/output/organizationrepository.go` | Create, AddMember, GetByAccountID |
| `core/ports/output/txmanager.go` | Begin, Commit, Rollback |
| `core/application/usecases/accounts/register/` | Full signup flow with tx, org creation |
| `core/application/usecases/projects/` | create, get, list, delete — real handlers |
| `core/application/usecases/projects/repositories/` | add, list, remove |
| `core/application/usecases/projects/isstrackers/` | add, list, remove |
| `core/application/usecases/projects/directives/` | add, list, remove |
| `adapters/httpapi/platform/` | Routes, auth middleware, all handlers |
| `adapters/repositories/*/postgresql/` | All SQL implementations (accounts, orgs, projects) |
| `adapters/authprovider/supabase/` | Full Supabase auth + JWKS + JWT |
| `presentation/service/` | main.go + internal/bootstrap with full DI |
| `infrastructure/postgresql/` | pgclient with context-aware transactions |

### Stubbed (TODO only)

| Package | Status | Notes |
|---------|--------|-------|
| `core/domain/job/` | doc.go only | |
| `core/domain/issue/` | doc.go only | |
| `core/domain/tracker/` | doc.go only | |
| `core/domain/schema/` | doc.go only | |
| `core/ports/output/llmclient.go` | TODO | Migrate interface from `src/core/ports/llm_client.go` |
| `core/ports/output/issuetracker.go` | TODO | Migrate interface from `src/core/ports/issue_tracker.go` |
| `core/ports/output/jobqueue.go` | TODO | **Stale** — jobs use PostgreSQL (see DB schema), not SQLite. This port name may need renaming to `jobrepository.go` |
| `core/ports/output/issuestore.go` | TODO | |
| `core/ports/output/schemastore.go` | TODO | |
| `core/ports/output/eventchannel.go` | TODO | |
| `core/ports/input/processllmrequest.go` | TODO | |
| `core/ports/input/createissue.go` | TODO | |
| `core/ports/input/enqueuejob.go` | TODO | |
| `core/ports/input/updateissue.go` | TODO | |
| `core/ports/input/getprojectcontext.go` | TODO | |
| `core/application/services/auth/` | TODO | |
| `core/application/services/orchestration/` | TODO | |
| `core/application/workers/jobworker.go` | TODO | |
| `core/application/workers/syncworker.go` | TODO | |
| `adapters/llmclient/anthropic/` | TODO | Real impl exists in `src/adapters/llmclient/anthropic/` |
| `adapters/llmclient/openai/` | TODO | Real impl exists in `src/adapters/llmclient/openai/` |
| `adapters/llmclient/deepseek/` | TODO | Real impl exists in `src/adapters/llmclient/deepseek/` — **migration source for Phase 1** |
| `adapters/issuetracker/github/` | TODO | |
| `adapters/issuetracker/jira/` | TODO | |
| `adapters/issuetracker/linear/` | TODO | |
| `adapters/issuetracker/notion/` | TODO | Real impl exists in `src/adapters/issuetracker/notion/` — **migration source for Phase 4** |
| `adapters/issuetracker/supabase/` | TODO | |
| `adapters/jobqueue/sqlite/` | Stub files | **Stale scaffold** — has repository.go, locker.go, checkpoint.go, mapper.go but all stubs. Jobs should use PostgreSQL per DB schema. This adapter should either be removed or repurposed. Phase 1 creates `adapters/repositories/jobrepository/postgresql/` instead |
| `adapters/issuestore/sqlite/` | Stub files | Has store.go, mapper.go — stubs. May move to PostgreSQL to match the rest of service |
| `adapters/schemastore/sqlite/` | TODO | |
| `adapters/eventchannel/supabase/` | TODO | |

### DB schema (Supabase migration)

Single migration file: `supabase/migrations/20260403000000_initial_schema.sql`

Tables: accounts, organizations, account_organizations, projects, repositories, isstrackers, directives, issues, isstracker_schemas, isstracker_field_mappings, isstracker_value_mappings, **jobs**, checkpoints, worktrees. All with RLS enabled (deny-all policies).

**Note**: The `jobs` table is in PostgreSQL (Supabase). The `adapters/jobqueue/sqlite/` stub is a leftover from the `src/` layout where jobs were SQLite-based. For MVP, jobs are PostgreSQL — new adapter goes in `adapters/repositories/jobrepository/postgresql/`.

### Migration strategy

New migrations use Supabase CLI: `supabase migration new <name>` creates a timestamped SQL file in `supabase/migrations/`. Applied with `supabase db push` (remote) or automatically on `supabase start` (local).

---

## source/client — 100% stubs

Zero functional code. Every file is either `doc.go` (domain) or `// TODO: implement`.

45+ files across 19 Go modules, 0 real implementations.

### Engine directories

| Directory | Go module | Status | MVP? |
|-----------|-----------|--------|------|
| `core/application/services/engine/hatsu1101/` | `naokiagents/client/core/application/engine/hatsu1101` | Stub | No — dead code, not a migration target. No equivalent in `src/` worth porting |
| `core/application/services/engine/hatsu1102/` | `naokiagents/client/core/application/engine/hatsu1102` | Stub | **Yes** — MVP engine. Migrate from `src/adapters/resolutionengine/hatsu2/` |
| `core/application/services/engine/muttsu1101/` | `naokiagents/client/core/application/engine/muttsu1101` | Stub | No |

**Naming note**: The directory names use a shortened scheme (hatsu1102) while the decisions doc uses full hex (hatsu010102). The existing module names and directory structure use the short form. For consistency, **keep the existing names** (`hatsu1102`) — the hex versioning scheme (`FFFFFF`) applies to the engine registry in service, not necessarily the directory names.

### Tool directories

| Directory | MVP? |
|-----------|------|
| `core/application/services/tools/platform/fs/` | Yes |
| `core/application/services/tools/platform/git/` | Yes |
| `core/application/services/tools/platform/shell/` | Yes |
| `core/application/services/tools/platform/web/` | No |
| `core/application/services/tools/composite/` | Yes |
| `core/application/services/tools/brave/` | No |
| `core/application/services/tools/duckduckgo/` | No |
| `core/application/services/tools/mcpbeta/` | No |
| `core/application/services/tools/multirepo/` | No |

---

## source/shared — 100% stubs

No `go.mod` yet. All 15 files are `// TODO: implement`.

Packages: `dto/`, `contracts/apiservice/`, `errors/`, `events/`

---

## Go module structure

Multi-module workspace. Each adapter and engine has its own `go.mod` with `replace` directives pointing to local paths. Module names follow `naokiagents/{service|client}/{path}`.

Example from `source/client/core/application/services/engine/hatsu1102/go.mod`:
```
module naokiagents/client/core/application/engine/hatsu1102
go 1.23
```

When `source/shared/` gets its `go.mod`, all modules that need shared types will add a `replace` directive:
```
require naokiagents/shared v0.0.0
replace naokiagents/shared => ../../../shared  // adjust relative path per module
```

This follows the same pattern already used across all existing modules.

---

## src/ (legacy — migration source, read-only)

The original monolith. Contains **real implementations** that are the migration source for the new layout.

**Rules**: never modify `src/`. Remove entirely after Phase 4. See [Phase 0 deprecation plan](./phase-0-infrastructure.md#4-src-deprecation-plan).

| src/ package | Migrates to | Phase |
|-------------|-------------|-------|
| `adapters/llmclient/deepseek/` | `source/service/adapters/llmclient/deepseek/` | 1 |
| `core/ports/llm_client.go` | `source/service/core/ports/output/llmclient.go` | 1 |
| `core/domain/tool/` | `source/client/core/domain/tool/` | 2 |
| `core/ports/tool_provider.go` | `source/client/core/ports/output/toolprovider.go` | 2 |
| `adapters/toolprovider/platform/fs/` | `source/client/.../tools/platform/fs/` | 2 |
| `adapters/toolprovider/platform/git/` | `source/client/.../tools/platform/git/` | 2 |
| `adapters/toolprovider/platform/shell/` | `source/client/.../tools/platform/shell/` | 2 |
| `adapters/toolprovider/composite/` | `source/client/.../tools/composite/` | 2 |
| `adapters/contextmanager/` | `source/client/.../services/context/` | 2 |
| `adapters/resolutionengine/hatsu2/` | `source/client/.../engine/hatsu1102/` | 2 |
| `adapters/workspace/git/` | `source/client/adapters/workspace/git/` | 2 |
| `adapters/issuetracker/notion/` | `source/service/adapters/issuetracker/notion/` | 4 |
| `infrastructure/notion/` | `source/service/infrastructure/notion/` | 4 |
| `core/application/usecases/discover_schema.go` | `source/service/.../usecases/discoverschema/` | 4 |
| `core/application/usecases/sync_issues.go` | `source/service/.../usecases/syncissues/` | 4 |
