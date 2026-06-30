# [RAP-02] Use case vs service

Which application layer owns new logic. Paths and files: [RUC-01..03], [RSC-01..04]. Library: [RAP-01]. Contracts: [RAP-03].

---

## Applicability

Before creating a package under `usecases/` or `services/`.

---

## Decision procedure

Apply in order; stop at the first match.

| Step | Condition | Outcome |
| ---- | --------- | ------- |
| 1 | Triggered **directly** by HTTP, job handler, or inbound webhook | **Use case** ([RUC-01]). Zero-domain adapter glue stays in adapters. |
| 2 | Stateless mechanics or factory only | **Library** ([RAP-01]) |
| 3 | Stable capability needing ports, organization-scoped access, enqueue, or orchestration **shared across inbound boundaries** | **Service** ([RSC-01]) |
| 4 | Otherwise — single inbound operation | **Use case** |

Multi-phase work under the **same** inbound trigger and **same** command/response **MUST** remain one use case ([RUC-03]) — not a service and not a second use case leaf.

Two callers is a **signal** for a service, not a requirement ([RSC-01]). Two callers sharing mechanics **MUST NOT** justify a service — widen **library** ([RAP-01]).

---

## Coupling

| Edge | Rule |
| ---- | ---- |
| `adapter → usecase` | Inbound: adapters invoke `Execute`; domain rules live in application, not adapters. |
| `usecase → port` | Outbound: no `adapters/` imports ([RUC-02]). |
| `usecase → usecase` | **Forbidden** — extract a service. |
| `usecase → service → port` | Reuse path across use cases; **`interfaces.{Service}Service`** only ([RSC-03]). |
| Service graph | **Acyclic** ([RSC-02]). |
| Domain | Invariants in **`core/domain/`** — application coordinates. |

---

## Forbidden conclusions

| Thought | Reality |
| ------- | ------- |
| Two handlers | Library or two use cases — not auto-service |
| Needs a repository | Single inbound leaf → use case with port |
| Runs in a worker | Owning module by operation ([RUC-01]), not by channel |
| Library now, ports later | Promote to use case or service |
