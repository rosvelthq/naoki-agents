# Ports

Ports define the behavioral contracts between naoki's core and the outside world. They specify **what** must happen, not **how** — adapters handle the how.

Each port document describes the rules any adapter must follow, regardless of the underlying platform or service.

For adapter-specific implementation details, see [Adapters](../adapters/README.md).

## Port Index

| Port | Scope | Document |
|------|-------|----------|
| Issue Tracker | Syncing issues, readiness evaluation, complexity, returning tickets, change detection | [issue-tracker/](./issue-tracker/README.md) |
| LLM Client | Chat completion, tool use, streaming, token limits | [llm-client.md](./llm-client.md) |
| Job Queue | Job lifecycle, enqueue/dequeue, retry, stale recovery | [job-queue.md](./job-queue.md) |
| Workspace Manager | Git worktrees, branch management, workspace isolation | [workspace-manager.md](./workspace-manager.md) |
