# AgentRunner

## Overview

The AgentRunner is the execution loop at the heart of three pipeline phases: exploration, implementation, and verification. Unlike the direct LLM call phases (ingestion, synthesis, planning), these phases require iterative reasoning — the agent must examine code, run commands, and act on what it finds before it can produce a result. The runner manages this loop: it sends a message to the LLM, receives tool call requests, dispatches them through the tool system, feeds the results back to the LLM, and repeats until the phase completes, the iteration budget is exhausted, or a termination condition is reached.

---

## The Loop

```
┌─────────────────────────────────────────────┐
│                                             │
│   Send message ──► LLM responds             │
│        ▲               │                    │
│        │          Tool calls?               │
│        │         /           \              │
│        │        Yes           No            │
│        │         │            │             │
│   Feed results   │          Done ───► exit  │
│        ▲         ▼                          │
│        └── Execute tools                    │
│                                             │
└─────────────────────────────────────────────┘
```

Each iteration: the LLM receives the current conversation state and responds. If the response contains tool calls, those are dispatched concurrently to the tool system and the results are appended to the conversation as tool result messages. The loop then advances to the next iteration. If the LLM responds with no tool calls, the phase is considered complete and the runner exits with the final response.

---

## Tool System

Tools are provided through a **composite tool provider** that aggregates all available tools into a single interface the runner calls for dispatch.

### Platform Tools

Implemented in typed sub-packages under the tools domain. Each sub-package exports two things:

- `Definition()` — the tool schema advertised to the LLM
- `NewXxxHandler()` — a factory that returns the handler for that tool

**Filesystem tools (6):** read file, write file, list directory, create directory, delete file, move/rename file.

**Git tools (6):** status, diff, log, show, checkout, commit.

**Shell tool (1):** execute arbitrary shell commands within the worktree.

### MCP Tools

The MCP beta adapter exposes **5 meta-tools** that allow the agent to interact with MCP servers: list servers, list tools on a server, call a tool, list resources, read a resource. These are surfaced through the same composite provider interface as platform tools.

### Path Validation

All filesystem and git tool handlers call `tool.ValidatePath(root, relPath)` from the core domain before operating on any path. This prevents path traversal attacks by ensuring the resolved absolute path remains within the worktree root.

---

## Iteration Budgets

Each phase run is given a maximum number of tool-call loop iterations. The budget is set based on the **complexity classification** of the issue being processed:

| Complexity | Budget |
|------------|--------|
| SIMPLE     | lower  |
| STANDARD   | medium |
| COMPLEX    | higher |

The runner tracks the iteration count and halts when the budget is reached. Budget exhaustion is a distinct termination condition — it does not automatically mean failure; it triggers escalation logic (see below).

---

## Stagnation Detection

The runner monitors each iteration for **progress signals**. If the agent is moving toward a solution, signals are positive. Stagnation is detected when the runner observes one or more of these patterns:

- **Spinning** — the same tool calls repeated with identical arguments
- **Oscillation** — the agent alternates between two states without advancing
- **No progress** — many iterations with no meaningful change to artifacts
- **Diminishing returns** — each iteration yields less new information than the last

When stagnation is detected, the runner attempts **recovery strategies in order**:

1. **Simplify** — reduce scope, focus on the most constrained sub-problem
2. **Alternative approach** — prompt the agent to abandon the current strategy and try a different path
3. **Root cause analysis** — ask the agent to reason explicitly about why the current approach is failing
4. **Scope reduction** — further narrow what the phase is expected to produce

If all four strategies are attempted without breaking the stagnation, the runner terminates and the issue is returned to a human for intervention.

### Dynamic Escalation

If a SIMPLE issue exhausts its iteration budget without completing, it can be **re-classified as STANDARD** and the phase retried with a larger budget. This escalation is governed by the readiness and complexity policy documented in `ports/issue-tracker/`. A STANDARD issue that exhausts its budget does not automatically escalate further — it proceeds to stagnation recovery or human handoff.

---

## Termination

The runner exits through one of four paths:

| Condition | Outcome |
|-----------|---------|
| LLM responds with no tool calls | Success — final response returned to phase |
| Iteration budget exhausted | Escalation (if eligible) or stagnation recovery |
| Stagnation, all recovery strategies failed | Issue returned to human |
| Unrecoverable error (tool panic, LLM error) | Error propagated up to pipeline |
