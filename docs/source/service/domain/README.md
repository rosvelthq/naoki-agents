# Domain model

Core domain lives under `source/service/core/domain/`. It has **no** dependencies on infrastructure, HTTP, or databases — only the Go standard library.

**Product rules beyond single types:** [business-rules.md](./business-rules.md) · [continuous-delivery.md](./continuous-delivery.md) (code review → merge, `IN_REVIEW` agentic).

## Aggregates

### Ticket

The central entity. Lives inside a `TicketTracker`, which belongs to a `Project`, which belongs to an `Organization`.

| Field | Type | Notes |
|-------|------|-------|
| `ID` | UUID | |
| `Status` | `Status` | State machine — see below |
| `Priority` | `int` | |
| `Complexity` | `ComplexityTier` | Set by AI; `SIMPLE \| STANDARD \| COMPLEX` |
| `Confidence` | `int` (0–100) | AI confidence score — mirror of the latest evaluation row |
| `CreatorAccountID` | UUID | Account that created the ticket (nullable) |
| `AssignedAgentID` | UUID | Agent this ticket belongs to (nullable). Only tickets whose value equals the **Naoki** agent id enter the evaluation pipeline. |
| `DueDate` | `*time.Time` | Optional |

**Relations:** a ticket can be a child of another ticket (`CHILD_OF`) or blocked by another (`BLOCKED_BY`). These are explicit relation entities, not embedded fields.

**Threads / Messages:** org-scoped typed threads (`DISCUSSION`, `CHAT`, `SYSTEM`, `ASSISTANT`), optionally attached to a ticket; each contains messages authored by `USER`, `AGENT`, or `SYSTEM`.

### Status state machine

Valid statuses and allowed transitions:

```
BACKLOG ──→ TODO ──→ DOING ──→ REVIEWING ──→ DONE
   │         │        │                        ▲
   │         │        └──→ BLOCKED ────────────┘
   │         │                 ↑
   └─────────┴─────────────────┘
                               ↓
                          CANCELLED (from any non-final status)
```

Terminal statuses: `DONE`, `CANCELLED`. No transitions out.

`Status.CanTransitionTo()` enforces this at the value-object level. The application layer never bypasses it.

### Agentic tag (orthogonal to status)

Many statuses carry an optional **`agentic`** string describing Naoki pipeline phase. It is validated per status in `core/domain/ticket/agentic.go` and in `tkt_tickets_agentic_check`.

For **`IN_REVIEW`**, agentic distinguishes review queue, in-progress review, multi-repo pending verdicts, approved/rejected outcomes, and delivery failures (`MERGE_FAILED`, `REVIEW_FAILED`). See [continuous-delivery.md](./continuous-delivery.md) for product meaning of each value and when the card may reach **DONE**.

**Predicates available on `Status`:**
- `IsProcessable()` — the agent may pick this ticket up
- `IsFinal()` — `DONE` or `CANCELLED`
- `IsBlocked()` — `BLOCKED`

### Cascade transition rules

`ticketmove.TicketMoveService` (`core/application/services/ticketmove/`) runs **every** persisted status change through cascade logic. For each step it calls `ticket.Ticket.ApplyMove` (domain invariants) then `TicketRepository.Update`; cascades live in `svc_cascade.go`, not in a separate domain service.

**When a ticket becomes DONE:**
1. Find all tickets that are `BLOCKED_BY` this ticket.
2. For each dependent: if **all** its blockers are now `DONE`, automatically transition it to `TODO`.
3. Find the parent ticket (if any). If **all** children are `DONE`, automatically transition the parent to `DONE` too — recursively, up to depth 10.

**When a ticket becomes BLOCKED:**
1. Find all tickets that are `BLOCKED_BY` this ticket (transitive).
2. Cascade `BLOCKED` downstream to all of them.

**When a ticket leaves BLOCKED:**
1. Check remaining blockers. If none are `BLOCKED` or active, allow the transition.

This means you **never** manually manage cascades — call `TicketMoveService.Move` (HTTP transition handler, workers, and ticket use cases all use this) and the service handles the rest.

**Depth cap.** Parent and dependent chains are walked up to **depth 10** to guard against cycles in malformed relations. Exceeding the cap returns an error and rolls back the whole transition transaction.

### TicketEvaluation (append-only)

A separate aggregate in `core/domain/ticket/evaluation.go`. Every evaluation run writes a new row; rows are never updated or deleted.

| Field | Notes |
|-------|-------|
| `Verdict` | `AMBIGUOUS \| COMPLEX \| MEDIUM_OR_LOWER` |
| `Complexity` | `SIMPLE \| STANDARD \| COMPLEX` or nil |
| `Confidence` | int 0–100 |
| `Summary`, `Reasoning` | AI-produced text |
| `Source` | `evaluation` (from the pipeline) or `human` (manual) |
| `SourceRef` | Opaque — for pipeline evaluations this is the job id |

The `Confidence` and `Complexity` columns on `tickets` mirror the **latest** evaluation row for that ticket. That write happens in the `apply` use case of the evaluation pipeline.

### Agent

Small aggregate in `core/domain/agent/agent.go`. Rows live in `agents` and almost never change. The row with `type = 'naoki'` is the special one: its id is what gates the evaluation pipeline. A ticket with any other `assigned_agent_id` (or null) is still a valid ticket; it just will not be picked up.

### Project

Groups repositories (code repos) and `Directive`s (AI instructions) under an organization.

A `Directive` has a `Kind` (`COMMAND | CONVENTION | RULE | WORKFLOW | GUIDE`) and free-text content. The AI layer uses these to shape its behavior for a specific project.

### VCS Installation

Represents a GitHub App installation on a user's account or organization. Stored as:

| Field | Notes |
|-------|-------|
| `Provider` | `GITHUB` (extensible to GitLab, Bitbucket) |
| `ExternalID` | Provider-native installation ID |
| `AccountLogin` | GitHub account/org login |
| `AccountType` | `User \| Organization` |
| `Status` | `active \| suspended \| deleted` |

The installation links a GitHub account to Naoki. One `VCSProvider` instance is scoped to one installation and uses its own cached token.

## Domain events

Events are emitted by domain operations and propagate through the system. Currently defined:

| Event | Emitted when |
|-------|-------------|
| `TicketCreated` | New ticket created |
| `TicketStatusChanged` | Any status transition |
| `TicketBlocked` | Ticket enters `BLOCKED` |
| `TicketUnblocked` | Ticket leaves `BLOCKED` |
| `TicketDecomposed` | Relation of type `CHILD_OF` added (parent was decomposed) |

## Rules for changing the domain

- **No imports** from adapters, infrastructure, or presentation — domain is the innermost layer.
- New business invariants belong in domain value objects or services, not use cases.
- Status transitions must go through `TicketMoveService.Move` (which uses `ApplyMove` + `Status.CanTransitionTo()`) — never set `ticket.Status` directly in a use case except when creating a new ticket row.
- Domain events are defined here; dispatching them is the application layer's job.
