# ナオキ — naoki-agents

Autonomous agent system that takes issues from a tracker, analyzes them, plans a solution, generates code, and delivers the result as a pull request.

## What It Does

naoki-agents watches an issue tracker for tasks assigned to the agent, processes them through a multi-phase agentic pipeline, and produces working code changes — fully autonomously. It also supports direct prompt-based interaction for ad-hoc tasks.

### Interaction Model

- **Automatic** — Polls the issue tracker, picks up assigned issues, prioritizes by urgency and due date, and processes them.
- **Direct** — Accepts explicit prompts or requests from the user.
- **Devolutive** — If an issue is ambiguous or under-specified, the agent returns it with a comment explaining what's missing, then waits for clarification.

## Architecture

Hexagonal architecture (ports & adapters) in **Go**. The core logic is isolated from infrastructure, making LLM providers, issue trackers, job queues, and tools swappable without touching the business logic.

```
src/
  core/
    domain/         # Entities, value objects, business rules
    ports/          # Interfaces to external systems
    application/
      usecases/     # Entry points: process_issue, sync_issues, retry/cancel
      services/     # Agent runner, context builder, planner
      workers/      # Background job consumers
      dto/          # Data transfer objects between layers
  adapters/
    llmclient/      # LLM provider implementations
    issuetracker/   # Issue tracker integrations
    jobqueue/       # Queue backends
    toolprovider/   # Platform tools & MCP tools
  infrastructure/   # Shared infra (SQLite, Notion clients)
  presentation/
    worker/         # Main entry point — background worker process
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

## MVP Stack

| Component | Technology |
|-----------|------------|
| Language | Go |
| LLM Provider | DeepSeek |
| Issue Tracker | Notion |
| Job Queue | SQLite |
| Workspace | Git worktrees (one per issue) |
| PR Creation | GitHub CLI (`gh`) |
| Deployment | Local binary |

## Main Flow

```
Issue Tracker (Notion)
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
         (DeepSeek) (fs,git) (worktree)
                       │
                       ▼
                 PR on GitHub
```

## Tools

The agent has access to platform tools and MCP-connected external tools.

**Platform tools**: `read_file`, `write_file`, `edit_file`, `list_directory`, `search_files`, `find_files`, `git_status`, `git_diff`, `git_commit`, `git_log`, `git_checkout`, `git_branch`, `shell_exec`

**MCP tools**: List servers, list server tools, call a tool on a server, connect/disconnect servers.

## Configuration

| Type | Mechanism |
|------|-----------|
| Secrets | Environment variables (`DEEPSEEK_API_KEY`, Notion tokens, etc.) |
| System config | JSON/YAML (model tiers, loop limits, concurrency) |
| Workspace config | JSON/YAML (repo path, remote, tracker, project conventions) |

All configuration is read exclusively by the presentation layer and injected into other layers via constructors.

## Project Status

This project is in the **MVP design phase**. The architecture and domain model are documented; implementation has not started yet.

Design and port documentation live under [`docs/`](./docs/).

## Contributing

Contributions must follow the Git rules in **[CONTRIBUTING.md](./CONTRIBUTING.md)** (branches, commits, pull requests). **AI-assisted work:** read **[AGENTS.md](./AGENTS.md)** first; **[CLAUDE.md](./CLAUDE.md)** points Claude / Claude Code at the same expectations.

## License

Private — not yet licensed for public use.
