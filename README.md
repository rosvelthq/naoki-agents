# ナオキ — naoki-agents

Autonomous agent system that takes issues from a tracker, analyzes them, plans a solution, generates code, and delivers the result as a pull request.

## What It Does

naoki-agents watches an issue tracker for tasks assigned to the agent, processes them through a multi-phase agentic pipeline, and produces working code changes — fully autonomously. It also supports direct prompt-based interaction for ad-hoc tasks.

### Interaction Model

- **Automatic** — Polls the issue tracker, picks up assigned issues, prioritizes by urgency and due date, and processes them.
- **Direct** — Accepts explicit prompts or requests from the user.
- **Devolutive** — If an issue is ambiguous or under-specified, the agent returns it with a comment explaining what's missing, then waits for clarification.

## Architecture

Hexagonal architecture (ports & adapters) in **Go**. The core logic is isolated from infrastructure, making LLM providers, VCS providers, job queues, and repositories swappable without touching the business logic.

```
source/
  service/
    core/
      domain/       # Entities, value objects, business rules
      ports/        # Interfaces to external systems
      application/  # Use cases and services
    adapters/
      httpapi/      # HTTP handler and OpenAPI platform
      llmclient/    # LLM provider implementations (DeepSeek, Anthropic, OpenAI, mock)
      vcsprovider/  # VCS integrations (GitHub App)
      jobqueue/     # Queue backends (SQLite, mock)
      repositories/ # PostgreSQL repository implementations
      broadcastpublisher/ # Realtime broadcast (Supabase)
      authprovider/ # Auth integrations
      txmanager/    # Transaction managers
    infrastructure/ # Shared infra utilities
    presentation/
      service/      # HTTP API entrypoint + E2E tests
        workbench/  # React/Vite frontend (dev UI)
  client/           # Client-side core, adapters, presentation
  shared/           # Contracts, DTOs, events, errors
scripts/
  check-secrets/    # Pre-commit secret scanner (Go)
  service/
    dotenv/         # .env loader → shell exports or JSON
    run/            # Run the API server with env loaded
    test/           # Run all service module tests (excludes E2E)
    workbench/      # Run Vite dev server with env loaded
    e2e/            # Start Supabase + run integration tests
```

### Dependency Flow

```
domain  ←  ports  ←  usecases / services  ←  adapters  ←  presentation
```

Only the presentation layer reads configuration and performs dependency injection. Everything else receives dependencies via constructor injection.

## Agentic Pipeline

Issues flow through a 7-phase pipeline, where each phase uses the appropriate model tier:

```
Ingestion → Exploration → Synthesis → Planning → Implementation → Verification → Done
                                         ↑                              │
                                         └───── (retry on failure) ─────┘
```

| Phase | Purpose | Model Tier |
|-------|---------|------------|
| Ingestion | Parse and structure the issue into an `IssueContext` | None / Light |
| Exploration | Read files, search symbols, understand the codebase | Light |
| Synthesis | Produce a clear problem definition from exploration | Light / Medium |
| Planning | Generate a deterministic, verifiable solution plan | Medium |
| Implementation | Execute the plan step by step — write code | Heavy |
| Verification | Review changes against the plan, run tests | Light / Medium |
| Iteration | Re-plan and re-implement if verification fails | — |

Each phase can run its own agentic loop (ReAct + JSON tool calling) with configurable iteration limits, token budgets, and timeouts.

### Design Principles

1. **Separation of intelligence** — Cheap exploration, reasoned planning, precise implementation. Not everything goes to the heavy model.
2. **Ports and adapters** — Every external integration is replaceable without touching the core.
3. **Simplicity first** — SQLite before Postgres, channels before NATS, binary before Docker.
4. **Autonomy with limits** — The agent operates independently but has token budgets, phase timeouts, iteration caps, and bounded retries.
5. **Resumability** — Interrupted work resumes from checkpoints, never restarts from zero.

## Stack

| Component | Technology |
|-----------|------------|
| Language | Go |
| LLM Providers | DeepSeek, Anthropic, OpenAI (swappable) |
| VCS Provider | GitHub App |
| Database | PostgreSQL (Supabase) |
| Auth | Supabase Auth |
| Job Queue | SQLite |
| Workspace | Git worktrees (one per issue) |
| PR Creation | GitHub CLI (`gh`) |
| Frontend | React + Vite (workbench) |
| Deployment | Local binary |

## Main Flow

```
Issue Tracker
       │
       ▼
  sync_issues ──→ Job Queue (SQLite)
                       │
                       ▼
                issue_worker
                       │
                       ▼
              process_issue (use case)
                       │
                       ▼
              agent_runner (service)
               ┌──────┼──────┐
               ▼      ▼      ▼
          LLM Client  Tools  Workspace
                    (fs,git) (worktree)
                       │
                       ▼
                 PR on GitHub
```

## Tools

The agent has access to platform tools and MCP-connected external tools.

**Platform tools**: `read_file`, `write_file`, `edit_file`, `list_directory`, `search_files`, `find_files`, `git_status`, `git_diff`, `git_commit`, `git_log`, `git_checkout`, `git_branch`, `shell_exec`

**MCP tools**: `mcp_list_servers`, `mcp_list_tools`, `mcp_call_tool` — list a project's configured MCP servers, list a server's tools, and call a tool. Servers are registered per project (HTTP remote transport). OAuth-protected servers are discovered (RFC 9728) and authorized via a "Connect" flow — never configured by hand; static-header auth is also supported.

## Configuration

| Type | Mechanism |
|------|-----------|
| Secrets | Environment variables (LLM API keys, GitHub App credentials, Supabase keys) |
| System config | JSON/YAML (model tiers, loop limits, concurrency) |
| Workspace config | JSON/YAML (repo path, remote, tracker, project conventions) |

All configuration is read exclusively by the presentation layer and injected into other layers via constructors.

## Development

Run helper scripts with **[GoDo](https://github.com/MY-RV/godo)** (`v0.2+`) from the repo root. [`godo.yaml`](./godo.yaml) is the catalog — that is the default interface:

```bash
godo service preflight
godo service seed demo
godo --preview service test
```

Fallback (no godo on `PATH`): `go run -C scripts/<source>/<command> .` with the same tokens and trailing args.

| Command | Purpose |
|---------|---------|
| `godo service preflight` | Local dev preflight: Supabase + Docker + compose (`--minimal` for day-1) |
| `godo service down` | Stop compose services + local Supabase (reverse of preflight) |
| `godo service start` | Runs preflight, then starts the API with `.env` loaded (`--skip-preflight` to skip) |
| `godo service workbench` | Start the Vite dev UI with `.env` + Supabase env merged |
| `godo service test` | Run all service module tests (E2E excluded) |
| `godo service e2e` | Start local Supabase, then run integration tests |
| `godo service dotenv` | Print `.env` as `export` lines or JSON |
| `go run -C scripts/check-secrets .` | Scan the Git index for leaked secrets (pre-commit / CI; single-segment path, godo fallback) |

`.env` lives at `source/service/presentation/service/.env`. See [environments](./docs/source/service/operations/environments.md) for per-environment variables.

## Project Status

Implementation is in progress. The core domain, ports, and adapters are established; active work is on the HTTP API, GitHub App integration, and the Vite workbench UI.

Design and port documentation live under [`docs/`](./docs/).

## Contributing

Contributions must follow the Git rules in **[CONTRIBUTING.md](./CONTRIBUTING.md)** (branches, commits, pull requests). **AI-assisted work:** read **[AGENTS.md](./AGENTS.md)** first; **[CLAUDE.md](./CLAUDE.md)** points Claude / Claude Code at the same expectations.

## License

Private — not yet licensed for public use.
