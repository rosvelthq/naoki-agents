# [RSC-03] Interface contract

Public application contracts for services: where interfaces live, how they are named, and how callers depend on them.

Placement: [RSC-01] Service placement. Files: [RSC-02] Package scaffold. Implementation shape: [RSC-04] Code shape.

---

## Applicability

Every service package at `services/{group}/{service}/` and every exported service method on `interfaces.{Service}Service`.

---

## Directives

### Interface location (project decision)

Naoki centralizes application-layer contracts in `core/application/interfaces/`. This is an **explicit project boundary**, not a universal property of application services.

Trade-offs accepted in this codebase:

- one growing `interfaces` package instead of consumer-defined interfaces;
- contracts live apart from their implementing packages;
- every service needs a global contract before bootstrap wiring.

The public service contract **MUST** be declared in `core/application/interfaces/`.

The contract **MUST NOT** be declared as a package-local `Service` interface inside `services/{group}/{service}/`.

The contract file **MUST** be named `{service}_service.go`, where `{service}` is the literal leaf segment of the service path — not a resegmented or word-split form.

| `{service}`          | Contract file              | Interface                   |
| -------------------- | -------------------------- | --------------------------- |
| `broadcast`          | `broadcast_service.go`     | `BroadcastService`          |
| `jobdispatch`        | `jobdispatch_service.go`   | `JobDispatchService`        |
| `ticketmove`         | `ticketmove_service.go`    | `TicketMoveService`         |
| `organizationinvite` | `organizationinvite_service.go` | `OrganizationInviteService` |

PascalCase for the interface identifier is derived from `{service}` for readability (`jobdispatch` → `JobDispatchService`); the filename keeps the path segment unchanged (`jobdispatch_service.go`, not `job_dispatch_service.go`).

### Interface naming

The interface **MUST** be named `{Service}Service` in PascalCase derived from `{service}` (see table above).

Method names **MUST** be verbs or verb phrases at the application boundary (`Publish`, `Enqueue`, `Move`, `LoadPendingForAccount`).

### Constructor return type

The sole exported constructor in `{service}_service.go` **MUST** be named `NewService` and **MUST** return `interfaces.{Service}Service`:

```go
func NewService(deps ...) interfaces.BroadcastService
```

Returning the interface hides concrete methods and requires a pre-declared contract. That is deliberate in Naoki's bootstrap wiring.

`NewService` **MUST NOT** return an error. Invalid required wiring **MUST** be rejected in the constructor (see [RSC-04] Dependency wiring policy).

### Interface assertion

Each concrete type that `NewService` may return **MUST** satisfy `interfaces.{Service}Service` at compile time. When `NewService` may return more than one concrete type, each such type **MUST** have its own assertion.

The assertion **MUST** refer to the concrete type chosen by the package — not a universal name:

```go
var _ interfaces.BroadcastService = (*BroadcastService)(nil)
```

The concrete identifier is illustrative. Exported or unexported, any name that satisfies the interface is valid.

### Companion types

Companion types are request payloads, envelopes, markers, and small capability interfaces consumed by service methods (e.g. `BroadcastEnvelope`, `JobEnqueueRequest`).

**Marker interfaces** on the service contract (variadic or polymorphic parameters) **MUST** live in `core/application/interfaces/`.

Stable boundary structs that are part of the contract itself **MUST** live in `core/application/interfaces/` — not in a service or library package.

**Concrete implementers** of an existing marker **MUST** be placed by **owning boundary** — who creates and maintains the type. Caller count **MUST NOT** override owning boundary ([RSC-02] `library/` boundary).

| Owning boundary | Location | Example |
| --------------- | -------- | ------- |
| Shared pipeline or app-wide mechanics | `core/application/library/<area>/` | `jobenqueue/<kind>/` for `JobEnqueueRequest` |
| One inbound use case leaf | `core/application/usecases/{module}/{classification}/{subject}/{usecase}/library/` | `TicketCreated` in `…/resources/tickets/create/library/` |
| One service package | `services/{group}/{service}/library/` | `TicketStatusChanged` in `services/ticketmove/library/` |

Concrete types **MUST NOT** force a new method on `{Service}Service` when the existing method already accepts the marker interface ([RSC-02] Variants of one operation). **Variants of one operation** **MUST** be added by new implementing types, not by extending the service interface with one method per variant ([RSC-02]).

The service **MUST NOT** import caller packages to reach a concrete type.

### Documentation on the contract

The interface comment **MUST** state the service capability in one sentence.

When behavior has non-obvious batching, idempotency, or partial-failure semantics, the interface comment **MUST** document them so callers do not infer guarantees from method names alone.

### Caller dependency rule

Application callers **MUST** depend on `interfaces.{Service}Service` and **MUST NOT** import the concrete service package.

Bootstrap wiring **MUST** import the concrete service package to call `NewService`.

Tests **MAY** import the concrete service package.

---

## Forbidden contracts

- Constructors named `New` instead of `NewService`.
- Package-local `type Service interface` in `services/{group}/{service}/`.
- One interface method per job kind, envelope kind, or entity variant when a shared method with interface-typed parameters already covers the operation.
- Adapter types or HTTP-specific shapes on the service interface.
