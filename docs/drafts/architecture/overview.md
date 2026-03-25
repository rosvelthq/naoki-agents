# Architecture Overview

## Overview

Naoki-agents is a Go-based autonomous coding system that reads issues from project trackers (Notion, Linear), processes them through a structured 6-phase pipeline, and produces pull requests. The system is built on hexagonal (ports and adapters) architecture, keeping the core domain isolated from external dependencies. Infrastructure concerns — LLM providers, databases, issue trackers, version control — plug in through well-defined port interfaces. A thin presentation layer wires everything together and manages the process lifecycle.

---

## Hexagonal Architecture

The codebase is divided into four layers: core, ports, adapters, and presentation.

```
┌─────────────────────────────────────────────────────────────┐
│                        Presentation                         │
│              (worker process, config, DI wiring)            │
└────────────────────────────┬────────────────────────────────┘
                             │
┌────────────────────────────▼────────────────────────────────┐
│                         Adapters                            │
│  ┌──────────────┐  ┌───────────────┐  ┌──────────────────┐  │
│  │  LLM Clients │  │  Job Queue    │  │  Issue Trackers  │  │
│  │ (DeepSeek,   │  │  (SQLite)     │  │  (Notion, Linear)│  │
│  │  Anthropic)  │  └───────────────┘  └──────────────────┘  │
│  └──────────────┘                                           │
└────────────────────────────┬────────────────────────────────┘
                             │  implements
┌────────────────────────────▼────────────────────────────────┐
│                           Core                              │
│  ┌─────────────┐  ┌──────────────┐  ┌────────────────────┐  │
│  │   Domain    │  │    Ports     │  │    Application     │  │
│  │  (entities, │  │ (interfaces: │  │  (pipeline, phase  │  │
│  │   models)   │  │  LLMClient,  │  │   runners, agent   │  │
│  │             │  │  JobQueue,   │  │   runner, tool     │  │
│  │             │  │  Tracker...) │  │   provider)        │  │
│  └─────────────┘  └──────────────┘  └────────────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

**Core** contains domain entities, port interfaces, and application services. It has no dependencies on external packages or infrastructure.

**Ports** are Go interfaces defined inside core (`ports` package). They describe what the application needs from the outside world: an LLM to call, a queue to read jobs from, a tracker to fetch issues from, a tool provider to give agents capabilities.

**Adapters** are implementations of those interfaces. Each adapter lives in its own package under `src/adapters/` and depends on core, not the other way around. Examples: SQLite job queue, DeepSeek and Anthropic LLM clients, Notion and Linear issue tracker adapters.

**Presentation** is the worker process (`src/presentation/worker/`). It loads configuration, constructs adapter instances, injects them into the application layer, and manages the App lifecycle including graceful shutdown.

---

## Go Module Structure

The repository is a multi-module Go workspace. Core and each adapter are separate Go modules.

```
go.work
src/
  core/
    go.mod          ← core module (no external infra deps)
  adapters/
    llmclient/
      deepseek/
        go.mod      ← replace directive → ../../../core
      anthropic/
        go.mod
    jobqueue/
      sqlite/
        go.mod
    issuetracker/
      notion/
        go.mod
      linear/
        go.mod
  presentation/
    worker/
      go.mod
```

Each adapter's `go.mod` contains a `replace` directive pointing its core dependency to the local `src/core` directory:

```
require github.com/naoki/agents/core v0.0.0
replace github.com/naoki/agents/core => ../../../core
```

This structure enforces the dependency rule at the module boundary: core cannot import adapters because adapters are separate modules. It also means adapters can be developed and tested independently, and different adapters can use different versions of third-party libraries without conflicts.

---

## High-Level Flow

```
Issue Tracker
    │
    │  poll for new issues
    ▼
Job Queue (SQLite)
    │
    │  worker dequeues job
    ▼
Pipeline (6 phases)
    │
    ├─ 1. Ingestion      — fetch issue details, build context
    ├─ 2. Exploration    — agent explores the codebase (tool loop)
    ├─ 3. Synthesis      — summarise findings, build a shared understanding
    ├─ 4. Planning       — produce a step-by-step implementation plan
    ├─ 5. Implementation — agent executes the plan (tool loop)
    └─ 6. Verification   — agent checks its own work (tool loop)
    │
    ▼
Pull Request
```

Phases 1, 3, and 4 (ingestion, synthesis, planning) make direct LLM calls and produce structured outputs. Phases 2, 5, and 6 (exploration, implementation, verification) run an AgentRunner loop: the LLM drives tool use iteratively until it decides the phase is complete.

Each phase receives an `LLMOptions` value that specifies which model tier to use. The pipeline resolves the concrete model name for each tier from the `agentModels` map configured at startup.

---

## Key Design Decisions

**Compile-time interface checks.** Every adapter asserts it satisfies its port at compile time:

```go
var _ ports.LLMClient = (*Client)(nil)
```

This turns a missing method into a build error rather than a runtime panic, and makes the relationship between adapter and port explicit in the source.

**Adapter isolation.** Each adapter is a separate Go module with its own dependency graph. An LLM client adapter can vendor a large SDK without affecting other adapters or core. Adding a new provider means adding a new directory with its own `go.mod` — nothing else changes.

**Tool system.** Agents are given capabilities through a composite tool provider that aggregates two categories of tools:

- *Platform tools* — filesystem operations, git operations, shell execution. These are built-in and always available.
- *MCP tools* — tools exposed by external Model Context Protocol servers, loaded and proxied at runtime.

All filesystem tool calls pass through a path validation utility (`tool.ValidatePath`) that prevents path traversal outside the worktree root.

**CommandRunner interface duplication.** The `git`, `shell`, and `workspace/git` sub-packages each define their own `CommandRunner` interface rather than sharing one. This avoids import cycles between sub-packages. Go's structural typing means any type that satisfies the interface works, so the duplication carries no runtime cost and no coupling.
