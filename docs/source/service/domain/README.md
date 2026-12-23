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
| `Effort` | `Effort` | Set by evaluation. Values are `LIGHT`, `MODERATE`, and `HEAVY`. |
| `Confidence` | `int` (0–100) | AI confidence score set by evaluation |
| `CreatorAccountID` | UUID | Account that created the ticket (nullable) |
| `AssignedAgentID` | UUID | Assigned org agent (nullable). Stored in `tkt_ticket_agents`. |
| `DueDate` | `*time.Time` | Optional |

**Relations:** a ticket can be a child of another ticket (`CHILD_OF`) or blocked by another (`BLOCKED_BY`). These are explicit relation entities, not embedded fields.

**Threads / Messages:** org-scoped typed threads (`DISCUSSION`, `CHAT`, `SYSTEM`, `ASSISTANT`), optionally attached to a ticket; each contains messages authored by `USER`, `AGENT`, or `SYSTEM`.

### Status state machine

Valid statuses and allowed transitions:

```
BACKLOG      → TO_DO, CANCELLED
TO_DO        → IN_PROGRESS, BLOCKED, CANCELLED
IN_PROGRESS  → IN_REVIEW, BLOCKED, CANCELLED, TO_DO
IN_REVIEW    → IN_PROGRESS, DONE, BLOCKED, CANCELLED
BLOCKED      → TO_DO
DONE         → DELIVERED
DELIVERED    → (no outgoing transitions)
CANCELLED    → TO_DO
```

`IsFinal()` returns true for `DELIVERED` and `CANCELLED`.

`Status.CanTransitionTo()` checks this graph. Human HTTP transitions can bypass the graph.

### Agentic tag (orthogonal to status)

Many statuses carry an optional **`agentic`** string describing Naoki pipeline phase. It is validated per status in `core/domain/ticket/agentic.go` and in `tkt_tickets_agentic_check`.

For **`IN_REVIEW`**, agentic distinguishes review queue, in-progress review, approved or rejected outcomes, and delivery failures (`MERGE_FAILED`, `REVIEW_FAILED`). See [continuous-delivery.md](./continuous-delivery.md) for product meaning of each value and when the card may reach **DONE**.

**Predicates available on `Status`:**
- `IsProcessable()` — `BACKLOG` or `TO_DO`
- `IsFinal()` — `DELIVERED` or `CANCELLED`
- `IsBlocked()` — `BLOCKED`

### Cascade transition rules

`ticketmove.TicketMoveService` (`core/application/services/ticketmove/`) runs **every** persisted status change through cascade logic. For each step it calls `ticket.Ticket.ApplyMove` (domain invariants) then `TicketRepository.Update`; cascades live in `svc_cascade.go`, not in a separate domain service.

**When a ticket becomes DONE:**
1. Find all tickets that are `BLOCKED_BY` this ticket.
2. For each dependent: if **all** its blockers are now `DONE` and its `agentic` is `DEPENDENCY` or `PROACTIVE`, automatically transition it to `TO_DO`. Manual blocks stay.
3. Find the parent ticket (if any). If **all** children are `DONE`, automatically transition the parent to `DONE` too — recursively, up to depth 10.

**When a ticket becomes BLOCKED:**
1. Find all tickets that are `BLOCKED_BY` this ticket (transitive).
2. Cascade `BLOCKED` downstream to all of them.

**When a ticket leaves BLOCKED:**
1. Check remaining blockers. If none are `BLOCKED` or active, allow the transition.

This means you **never** manually manage cascades — call `TicketMoveService.Move` (HTTP transition handler, workers, and ticket use cases all use this) and the service handles the rest.

**Depth cap.** Parent and dependent chains are walked up to **depth 10** to guard against cycles in malformed relations. Traversal stops at the cap. Earlier cascade writes can commit.

### Ticket evaluation

Evaluation apply updates effort and confidence on the ticket and appends an `EVALUATED` event to `tkt_events`. It can enqueue `TICKETS_EXECUTION` or `DECOMPOSITION`. Both workers register when their prerequisites are met.

### Agent

Agents live in `org_agents`. Evaluation requires an active assignment in `tkt_ticket_agents`, an eligible status, a non-interactive ticket, a repository linked to the tracker’s project, and `INTERNAL__JOBS__AGENTIC__ENABLED=true`. See [workability checks](./business-rules.md#who-can-work-a-ticket).

### Project

Groups repositories under an organization.

A `Directive` has a `Kind` (`COMMAND | CONVENTION | RULE | WORKFLOW | GUIDE`) and free-text content. The organization catalog stores directives in `org_directives`, unique by organization and name. Directives can target projects, agents, repositories, globs, and job kinds.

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
