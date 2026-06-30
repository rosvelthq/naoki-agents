# [RAP-01] Library

Scope and boundaries for reusable application mechanics. Layer choice: [RAP-02]. Leaf/service `library/` file rules: [RUC-02], [RSC-02], [RUC-01] Support packages.

---

## Applicability

Packages of **stateless mechanics** or **factories** — not inbound entry points. Governs `core/application/library/` and every `library/` support package under use cases and services.

---

## Directives

### Boundary

| Kind | Meaning |
| ---- | ------- |
| **Stateless mechanics** | Functions and types: explicit inputs in, result out |
| **Factories** | Builders from explicit inputs — no injected ports |

Library **MUST NOT** import ports or adapters; perform I/O, enqueue, auth, organization-scoped access checks, or repository access; or expose orchestration entry points (`Execute`, `NewService`, …) on port-holding types.

Orchestration with ports **MUST** live in a use case ([RUC-03]) or service ([RSC-04]).

Library **MAY** import stdlib, `core/domain/`, `core/application/interfaces/` (contract types only), and siblings under the same `library/` tree.

The folder **MUST** be named `library/`. `helpers/`, `utilities/`, `util/` **MUST NOT** be used.

Adapters **MAY** import application library inward. Library **MUST NOT** import adapters.

### Scope law

Mechanics **MUST** sit in exactly one location — narrowest scope that avoids duplication:

| Priority | Path |
| -------- | ---- |
| 1 | `usecases/…/{usecase}/library/` |
| 2 | `usecases/…/{subject}/library/` ([RUC-01], last resort) |
| 3 | `core/application/library/…` |
| 4 | `services/{group}/{service}/library/` ([RSC-02]) |

Two callers **MAY** widen library scope. They **MUST NOT** by themselves justify a service ([RAP-02], [RSC-01]).

### Shared library layout

Group by **mechanics domain** — not a use case module mirror, not a delivery channel.

No fixed catalog of top-level names.

**Recommendation:** `{domain}/{facet}/` (e.g. `jobs/enqueue/`, `jobs/payload/`, `jobs/result/`) over many flat roots at `core/application/library/`.

`core/application/library/` **MUST NOT** import use case leaves or concrete service packages.

Marker **implementers** — placement by owning boundary: [RSC-03] Companion types.

---

## Forbidden

- Mechanics as sibling of a service under `services/{group}/`.
- Mechanics under `usecases/` outside permitted `library/` paths ([RUC-01], [RUC-02]).
- Adapter concerns (HTTP retry, SQL, wire formats) in application library.
