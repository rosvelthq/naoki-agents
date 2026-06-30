# [RSC-01] Service placement

Defines where application service packages live under `core/application/services/`: one cohesive capability per package, path layout, and when a service is warranted.

Package files, interface contracts, and code shape: [RSC-02] Package scaffold, [RSC-03] Interface contract, [RSC-04] Code shape.

---

## Applicability

Every **service package** at:

```txt
core/application/services/{group}/{service}/
```

`{group}/{service}/` is the service package. `{service}/library/` and its descendants are **support packages** — not service packages. Support packages do not require `NewService`, a service interface, an interface assertion, or `{service}_service.go`. No other service may exist below `{service}/`; `library/` is the only permitted exception to the service package depth.

---

## Directives

### When to create a service

Create a service when the logic represents a **stable application capability** that:

- requires **port injection**, **organization-scoped access**, **enqueue**, or **multi-step orchestration**, and
- does not belong naturally to a single inbound use case.

**Two or more callers** is a common signal, but not a requirement. A service may be correct with one caller when it marks a transactional boundary, coordinates ports, or encodes a reusable policy the architecture expects to grow.

Two callers sharing a pure function **MUST NOT** by itself justify a service.

### Pure mechanics placement

Port-free mechanics **MUST** live in exactly one of these locations — choose by scope, not by caller count:

| Scope | Location |
| ----- | -------- |
| Used only by one service | `services/{group}/{service}/library/` |
| Shared across services or application areas | `core/application/library/` |

Two callers do **not** convert pure mechanics into a service. No mechanics package may be placed as a sibling of a service under `{group}/`.

### Single responsibility (one service)

Each service package **MUST** own exactly **one** cohesive capability — named by what it **does**.

| `{service}`          | Cohesive meaning                                    |
| -------------------- | --------------------------------------------------- |
| `broadcast`          | Publish domain envelopes to realtime channels       |
| `jobdispatch`        | Enqueue background jobs from enqueue intents        |
| `ticketmove`         | Apply org-scoped ticket moves and their side effects |
| `organizationinvite` | Load and validate pending organization invites      |

A service **MAY** expose multiple methods when they serve the same capability (`Publish`, `Enqueue`, `Move`, `LoadPendingForAccount`, …).

Semantically different operations **MAY** share one service when they form one cohesive capability. They **MUST NOT** be forced into a single variadic method when each operation has distinct inputs, failure modes, or caller expectations ([RSC-02]).

A service **MUST NOT** group unrelated capabilities under one `{service}`.

### Path law

Every service package **MUST** live at exactly this depth:

```txt
core/application/services/{group}/{service}/
```

| Segment    | Role |
| ---------- | ---- |
| `{group}`  | Namespace label — groups related services; not a service package |
| `{service}` | The service — Go package name and capability name |

Go package name **MUST** equal `{service}` (the leaf segment).

There is no other valid path shape:

- depth 1 (`services/{service}/`) — **forbidden**
- additional service packages under `{service}/` — **forbidden** (`library/` is the sole permitted subdirectory)

`services/{group}/` **MUST NOT** be a service package (`{group}_service.go` **MUST NOT** exist there). Only `services/{group}/{service}/` is a service.

### Naming

Both segments **MUST** be lowercase nouns or established noun phrases; readable in bootstrap wiring and logs.

`{service}` **MUST** name what the package **does**. `{group}` **MUST** name the family it belongs to — pick any label that keeps paths stable and grep-friendly.

| Path | `{group}` | `{service}` |
| ---- | --------- | ----------- |
| `services/realtime/broadcast/` | `realtime` | `broadcast` |
| `services/jobs/jobdispatch/` | `jobs` | `jobdispatch` |
| `services/tickets/ticketmove/` | `tickets` | `ticketmove` |
| `services/agentloop/hatsu/` | `agentloop` | `hatsu` |

Both segments **MUST NOT** use generic names (`service`, `helper`, `manager`, `util`).

Both segments **MUST NOT** name a delivery channel (`http`, `worker`, `webhook`).

`{group}` **MUST NOT** mirror use case module trees (`services/tickets/evaluation/` as a stand-in for `usecases/tickets/capabilities/ticketsevaluation/`).

---

## Forbidden placements

- `services/{service}/` — depth 1.
- Additional service packages under `services/{group}/{service}/` — any path other than `library/` and its descendants.
- A wired service anywhere other than `services/{group}/{service}/`.
- `{group}/` containing `{group}_service.go`.
- Mechanics-only packages under `services/` except in `{service}/library/`.
- Mechanics packages as siblings of a service under `{group}/`.
