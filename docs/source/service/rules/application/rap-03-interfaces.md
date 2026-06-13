# [RAP-03] Interfaces

Admission and dependency rules for `core/application/interfaces/`. Service contract files: [RSC-03]. Use case contract: [RUC-03].

---

## Applicability

Shared **application-layer contracts** — not domain, not external I/O ports, not adapter-only wire types.

Shape per family: [RUC-03], [RSC-03], or a new rule when a family is introduced.

---

## Directives

### Package role

`core/application/interfaces/` is the **single** application contract package.

Implementers **MUST NOT** publish a duplicate public contract for the same boundary in their own package.

### Admission

Declare in `interfaces/` when **all** hold:

1. **Contract** — callers depend on it; one or more implementers exist or are planned at the boundary.
2. **Application layer** — not domain invariant, not adapter-internal shape.
3. **Shared** — two or more application packages, or application plus bootstrap.
4. **Stable boundary** — changes affect callers outside the owner.

**MUST NOT** declare here:

| Exclusion | Belongs in |
| --------- | ---------- |
| External I/O | `core/ports/` |
| Domain | `core/domain/` |
| Adapter-only types | that adapter |
| Orchestration struct | use case or service package |
| Mechanics without contract role | `library/` ([RAP-01]) |

Contract families are **extensible**. Adding a family **MUST** satisfy admission above and **MUST** get its own file; per-method and per-type shape defer to [RUC-03], [RSC-03], or the family’s rule.

### Files

- **One primary concern per file.**
- Service interfaces: `{service}_service.go` ([RSC-03]).
- Markers and stable boundary structs consumed across callers **MUST** live here ([RSC-03] Companion types).
- Exported symbols **MUST** document non-obvious idempotency, partial failure, or ordering.

Variant extension **MUST** follow [RSC-02], [RSC-03] — not new surface when a marker already models the operation.

### Dependencies

- `interfaces/` **MUST NOT** import adapters, use case leaves, or concrete service packages.
- Application packages **MUST NOT** import adapters.
- Service callers **MUST** use `interfaces.{Service}Service` ([RSC-03]); use cases **MUST** wire as concrete `*UseCase` ([RUC-03]).
- Bootstrap **MAY** import concrete packages for wiring.

---

## Forbidden

- Ports merged into this package.
- Concrete marker implementers in this package ([RSC-03] Companion types).
- Constructors (`NewUseCase`, `NewService`, …) declared here.
