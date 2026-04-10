# MVP Roadmap — 2026-04-03

Architecture: **Option B** — engine runs on client, service is LLM proxy + coordinator.

```
Service: auth, projects, jobs, LLM proxy, datasource sync, PR creation
Client:  engine (hatsu1102), tools (fs/git/shell), context manager, UI/CLI
Shared:  DTOs, API contracts, error codes
```

## Phases

| # | Name | Goal | Depends on | Blockers |
|---|------|------|------------|----------|
| 0 | [Infrastructure](./phase-0-infrastructure.md) | Tests, CI, build pipeline, external setup | — | — |
| 1 | [Service: jobs + LLM proxy](./phase-1-service-jobs-llm.md) | Service can receive job requests and proxy LLM calls | Phase 0 | — |
| 2 | [Client core](./phase-2-client-core.md) | Client can auth, run engine, execute tools | Phase 1 | — |
| 3 | [End-to-end flow](./phase-3-end-to-end.md) | `naoki resolve <issue>` → PR | Phase 1 + 2 | GitHub App must be created (see Phase 0) |
| 4 | [Datasource sync](./phase-4-datasource-sync.md) | Service pulls issues from Notion | Phase 1 | **Notion public integration not created yet** |
| 5 | [CLI + events](./phase-5-cli-events.md) | Full CLI, event notifications | Phase 3 | — |

Phase 4 can run in parallel with 2-3 (code migration), but end-to-end testing is blocked until the Notion integration exists. Fallback: seed issues via SQL.

## Key conventions

- **DB migrations**: Supabase CLI — `supabase migration new <name>`, applied with `supabase db push`
- **Go modules**: multi-module workspace, each package has own `go.mod` with `replace` directives for local deps. Pattern: `naokiagents/{service|client}/{path}`
- **Engine naming**: directories use short form (`hatsu1102`), engine registry in service uses hex version (`hatsu010102`)
- **Migration source**: real implementations live in `src/` (legacy monolith), migrated to `source/` per phase. `src/` is read-only — never modify, remove after Phase 4
- **Testing**: unit tests per use case/adapter (mock ports), integration tests against local Supabase. See Phase 0
- **Build**: service = plain Go build, client = garble + ldflags (production) or plain Go (dev). See Phase 0

## Other docs

- [Current state](./current-state.md) — what's real vs stubbed in source/, migration table from src/
- [Security](./security.md) — trust model, binary protection, what's protected where
- [Out of scope](./out-of-scope/) — conversations, muttsu, checkpoints, and everything deferred
