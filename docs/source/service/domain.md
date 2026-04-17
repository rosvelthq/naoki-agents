# Domain model

Core domain lives under `source/service/core/domain/`. It has **no** dependencies on infrastructure, HTTP, or databases — only the Go standard library.

## Aggregates

### Ticket

The central entity. Lives inside a `TicketTracker`, which belongs to a `Project`, which belongs to an `Organization`.

| Field | Type | Notes |
|-------|------|-------|
| `ID` | UUID | |
| `Status` | `Status` | State machine — see below |
| `Priority` | `int` | |
| `Complexity` | `ComplexityTier` | Set by AI; `TRIVIAL \| SMALL \| MEDIUM \| LARGE \| XLARGE` |
| `Confidence` | `int` (0–100) | AI confidence score |
| `CreatorID` | UUID | Account that created the ticket |
| `DueDate` | `*time.Time` | Optional |

**Relations:** a ticket can be a child of another ticket (`CHILD_OF`) or blocked by another (`BLOCKED_BY`). These are explicit relation entities, not embedded fields.

**Threads / Messages:** a ticket has typed threads (`DISCUSSION`, `WORKLOG`, `REVIEW`, `SYSTEM`, `CHAT`), each containing messages authored by `USER`, `AGENT`, or `SYSTEM`.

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

**Predicates available on `Status`:**
- `IsProcessable()` — the agent may pick this ticket up
- `IsFinal()` — `DONE` or `CANCELLED`
- `IsBlocked()` — `BLOCKED`

### Cascade transition rules

The `TransitionService` (domain service, `core/domain/ticket/transition_service.go`) runs **every** status change through cascade logic. This is the most non-obvious part of the domain.

**When a ticket becomes DONE:**
1. Find all tickets that are `BLOCKED_BY` this ticket.
2. For each dependent: if **all** its blockers are now `DONE`, automatically transition it to `TODO`.
3. Find the parent ticket (if any). If **all** children are `DONE`, automatically transition the parent to `DONE` too — recursively, up to depth 10.

**When a ticket becomes BLOCKED:**
1. Find all tickets that are `BLOCKED_BY` this ticket (transitive).
2. Cascade `BLOCKED` downstream to all of them.

**When a ticket leaves BLOCKED:**
1. Check remaining blockers. If none are `BLOCKED` or active, allow the transition.

This means you **never** manually manage cascades — call `TransitionTicket` use case and the domain handles the rest.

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
- Status transitions must go through `Status.CanTransitionTo()` and `TransitionService` — never set status directly in a use case.
- Domain events are defined here; dispatching them is the application layer's job.
