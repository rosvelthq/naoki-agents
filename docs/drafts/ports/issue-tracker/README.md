# Issue Tracker Port

This port defines how naoki interacts with any external issue tracking system (Notion, Jira, Linear, GitHub Issues, etc.). It is the boundary between naoki's internal logic and the outside world of tasks, tickets, and human collaboration.

The documents in this directory define **behavioral rules** — not implementation details. Any adapter that implements this port must follow these rules regardless of the underlying platform.

## Scope

The issue tracker port is responsible for:

- **Syncing issues** — fetching tasks assigned to the agent, detecting new or changed work
- **Evaluating readiness** — determining whether an issue has enough information to be worked on
- **Decomposing work** — breaking oversized issues into sub-tasks with parent references
- **Communicating** — posting progress, asking clarification questions, reporting results
- **Managing status** — transitioning issues through a lifecycle that reflects actual work progress
- **Maintaining context** — keeping a structured context block on each issue with branch, PR, phase, and operational state
- **Detecting change** — knowing when a human has responded, updated, or reassigned work

It is **not** responsible for: resolving issues (that's the resolution engine), managing code (that's the workspace manager), or choosing models (that's the pipeline).

## Documents

| Document | Question it answers |
|----------|-------------------|
| [Readiness & Complexity](./readiness-and-complexity.md) | How does naoki evaluate readiness, handle complexity, decompose large issues, and maintain a context block? |
| [Returning a Ticket](./returning-a-ticket.md) | Under what conditions should naoki stop working and give control back to a human? |
| [Change Detection](./change-detection.md) | How does naoki know that a human has responded or that an issue has been updated? |

## Core Principles

1. **Adapter-agnostic** — Rules are defined in terms of behaviors, not platform features. If a tracker doesn't support labels, the adapter finds an equivalent (comments, custom fields, tags).

2. **Read-heavy, write-light** — Naoki reads aggressively (issues, comments, attachments, history) but writes conservatively. Every comment posted should carry signal, never noise.

3. **Forward momentum** — The system is biased toward making progress. When stuck, it tries to unblock itself before escalating. When information is missing, it asks specific questions and eventually proceeds with documented assumptions.

4. **Human-in-the-loop by design** — Naoki doesn't pretend to be autonomous. It operates within a human workflow: humans assign work, naoki does it, humans review it. Escalation to a human is not a failure — it's a feature.

5. **Idempotent operations** — Every write operation must be safe to retry. Comments should be deduplicated, status transitions should be guarded, and no operation should corrupt state if executed twice.
