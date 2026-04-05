# Roadmap: Internal Issue Tracker

Build an internal issue tracker (Linear-like) — one per project — that becomes the canonical source of truth for all agent work.

## Why

Today Naoki depends entirely on external trackers (Notion). The internal tracker:

- **Decouples agent execution from external APIs** — agents read/write locally, sync happens asynchronously.
- **Normalizes heterogeneous sources** — Notion, Linear, GitHub Issues, or manual input all converge into one schema.
- **Enables offline and standalone operation** — projects can work without any remote tracker.
- **Unlocks internal tooling** — prioritization, scheduling, stagnation tracking, and metrics all query one store.

## Scope

One issue tracker per project. Created implicitly when the project is created. Remote trackers sync into it.

```
Remote Tracker A ──┐
Remote Tracker B ──┼──▶ [ Internal Tracker (per project) ] ──▶ Agent Pipeline
Manual input ──────┘
```

## Phases

| # | Phase | Description | Link |
|---|-------|-------------|------|
| 1 | [Domain & storage](./01-domain-and-storage.md) | Issue entity, SQLite schema, repository adapter | |
| 2 | [Core operations](./02-core-operations.md) | CRUD use cases, status transitions, priority queue | |
| 3 | [CLI & API surface](./03-cli-and-api.md) | `naoki issue` commands, REST endpoints | |
| 4 | [Sync engine](./04-sync-engine.md) | Bidirectional sync between remote trackers and internal store | |
| 5 | [Pipeline integration](./05-pipeline-integration.md) | Replace direct tracker reads — agents consume from internal tracker | |
| 6 | [Views & queries](./06-views-and-queries.md) | Filtering, sorting, search, dashboard-style output | |

## Out of scope (for now)

- Web UI / TUI
- Real-time collaboration
- Webhooks (pull-based sync first)
- Cross-project issue linking
