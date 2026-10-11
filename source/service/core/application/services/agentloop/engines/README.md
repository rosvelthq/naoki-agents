# Agent loop engines

Implementations of [`agentloop.AgentLoop`](../agent_loop.go). Each subdirectory is one engine strategy.

| Engine | Package | Role |
|--------|---------|------|
| **hatsu** | `naokiagents/services/agentruntime/hatsu` | Multi-turn tool loop: budgets, stall detection, concurrent read-only tools, virtual `done` / `give_up`. Used by `TICKETS_EXECUTION` today. |

Wire: `hatsu.New(hatsu.Config{...}, logger)` → pass as `agentloop.RunInput`’s loop dependency in the use case.
