# ナオキ — naoki-agents docs

## Architecture

System design, pipeline, and runtime model.

| Document | Content |
|----------|---------|
| [Overview](./architecture/overview.md) | Hexagonal architecture, module structure, how core/adapters/presentation fit together |
| [Pipeline](./architecture/pipeline.md) | The 6-phase pipeline: ingestion → exploration → synthesis → planning → implementation → verification |
| [Agent Runner](./architecture/agent-runner.md) | The agent execution loop: tool calls, iteration budgets, dynamic escalation |
| [Model Resolution](./architecture/model-resolution.md) | Complexity tiers, model selection, `ResolveModel` behavior |

## Ports

Behavioral rules for each port — the contract any adapter must follow.

| Port | Content |
|------|---------|
| [Issue Tracker](./ports/issue-tracker/README.md) | Syncing, readiness evaluation, complexity handling, returning tickets, change detection |
| [LLM Client](./ports/llm-client.md) | LLM interaction contract: chat completion, streaming, tool use, token limits |
| [Job Queue](./ports/job-queue.md) | Job lifecycle: enqueue, dequeue, retry, status transitions |
| [Workspace Manager](./ports/workspace-manager.md) | Workspace and git operations: worktrees, branches, isolation |

## Adapters

Implementation details for specific platforms and services.

| Adapter | Document |
|---------|----------|
| [Adapters overview](./adapters/README.md) | Index of all adapters |
| [Notion](./adapters/issue-trackers/notion.md) | Notion issue tracker adapter |
| [Linear](./adapters/issue-trackers/linear.md) | Linear issue tracker adapter |

## Projects

| Document | Content |
|----------|---------|
| [Projects](./projects/README.md) | What a project is, structure, CLI/REST operations |

## Configuration

| Document | Content |
|----------|---------|
| [Database](./configuration/database.md) | Data model: Project, Repository, Isstracker |
| [Worker](./configuration/worker.md) | Worker configuration: naoki.yaml, environment overrides, lifecycle |

## Contributing

| Document | Content |
|----------|---------|
| [Contribution rules](./contributing/README.md) | Branch naming, commits, and pull requests |
