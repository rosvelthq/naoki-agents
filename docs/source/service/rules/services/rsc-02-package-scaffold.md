# [RSC-02] Package scaffold

File layout and `library/` boundaries for every service package.

Placement: [RSC-01] Service placement. Public contract: [RSC-03] Interface contract. Per-file code shape: [RSC-04] Code shape.

---

## Applicability

Every service package at `services/{group}/{service}/` ([RSC-01] Path law). Go package name **MUST** equal `{service}`.

Support packages under `{service}/library/` are governed only by the `library/` boundary section below — not by root layout, `{service}_service.go`, or interface contract rules.

---

## Directives

### Root layout

Every service **MUST** contain at minimum:

```txt
{service}_service.go
```

Every service **SHOULD** contain:

```txt
{service}_test.go
```

When a service exposes **more than one exported method** with distinct inputs, failure modes, or caller expectations, each method **MUST** live in its own action file:

```txt
svc_{action}.go
svc_{action}_test.go
```

A service with **exactly one** exported method **MAY** keep that method in `{service}_service.go` instead of `svc_{action}.go`.

Multiple exported methods **MAY** share `{service}_service.go` only when they are thin delegations over the same validation envelope and ports (same error shape, same preconditions) — not when operations differ semantically ([RSC-01] Single responsibility).

Optional `library/` only. No other root subdirectories.

| File pattern           | Role                                                        |
| ---------------------- | ----------------------------------------------------------- |
| `{service}_service.go` | Implementation type, constructor, interface assertion, wiring |
| `{service}_test.go`    | Constructor and cross-action package tests       |
| `svc_{action}.go`      | One exported method on the implementation receiver          |
| `svc_{action}_test.go` | Tests for that method                                       |
| `library/`             | Port-free mechanics private to this service (optional)      |

Supporting types tightly coupled to one action **MAY** live in the same `svc_{action}.go` file. Shared types used by multiple actions **MAY** live in `{service}_service.go`.

### Action naming

`{action}` **MUST** be a verb or concise verb phrase describing one service operation (`publish`, `enqueue`, `move`, `load_pending_for_account`).

One exported method **MUST NOT** span multiple `svc_{action}.go` files.

Each exported method in its own action file **MUST** have a matching `svc_{action}.go`. That method **SHOULD** have `svc_{action}_test.go` when behavior is non-trivial.

### `services/{group}/{service}/library/` boundary

Scope: only `library/` **inside a service package**. This section does not govern `core/application/library/`.

| Belongs in `library/` | Does not belong in `library/` |
| --------------------- | ----------------------------- |
| Pure functions, explicit inputs | Injected ports |
| Shared types with no I/O | Calls to other services |
| Stateless mechanics | Exported service methods |
| Types implementing `interfaces.*` companion types private to this service | Constructor or interface assertion |

Port-dependent logic **MUST** stay as methods on the concrete implementation type in `svc_{action}.go` or `{service}_service.go` — not in `library/`.

Service packages **MAY** import their own `library/`. Code under `library/` **MAY** import stdlib, `core/domain/`, `core/application/interfaces/`, and packages under the same `library/`.

Port-free mechanics used only by this service **MUST** live in `{service}/library/`. Port-free mechanics shared across services or application areas **MUST** live in `core/application/library/` (e.g. `jobenqueue/<kind>/` request types used by many use cases). Two callers do not by themselves move mechanics from `{service}/library/` to `core/application/library/` — the decision is whether the mechanics are genuinely shared, not how many packages import them today.

`helpers/` **MUST NOT** be used.

### Variants of one operation

When **variants of the same operation** share one method signature (e.g. new job kinds for `Enqueue`, new envelope types for `Publish`), add implementing types per [RSC-03] Companion types — not as new methods on the service interface.

```go
// Same operation, new variant — OK without interface growth:
Enqueue(ctx, requests ...interfaces.JobEnqueueRequest)
```

The service interface **MUST NOT** gain a new method per variant when a variadic parameter or interface-typed request already expresses the intent (e.g. not `EnqueueEvaluation`, `EnqueueExecution`, … on `JobDispatchService`).

Semantically different operations **MAY** be separate methods even within one service:

```go
CreateInvite(...)
RevokeInvite(...)
LoadPendingForAccount(...)
```

Do **not** collapse unrelated operations into one variadic method to avoid interface growth.

### Dependency boundaries

- Service packages **MAY** import `core/domain/`, `core/ports/output/`, `core/application/interfaces/`, and `core/application/library/`.
- Service packages **MAY** depend on other services via `interfaces.*` contracts.
- The dependency graph between services **MUST** remain acyclic. Interface indirection avoids import cycles but does not justify operational cycles (`ticketmove → broadcast → jobdispatch → ticketmove`).
- Service packages **MUST NOT** import adapters.
- Service packages **MUST** inject output ports via the constructor (typically as fields on the implementation type).
- Domain invariants **MUST** remain in `core/domain/`; services coordinate, they do not replace domain rules.

---

## Forbidden layouts

- Root filenames `service.go` or `handler.go` instead of `{service}_service.go`.
- Port-dependent orchestration in `library/`.
- Any path other than `services/{group}/{service}/` for a service package ([RSC-01]).
- Additional service packages under `{service}/` other than `library/`.
