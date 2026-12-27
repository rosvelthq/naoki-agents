# Service documentation

Map of the Naoki backend (`source/service/`): hexagonal layout, domain rules, references, and operations. **Step-by-step request and job traces** live under [flows/](flows/README.md) — not duplicated here.

**Ten-minute path:** this page → [domain/business-rules.md](domain/business-rules.md) → [flows/jobs/run-ticket-evaluation.md](flows/jobs/run-ticket-evaluation.md).

## What the service does

Naoki connects issue trackers, GitHub repos, and an agent pipeline: evaluate tickets, decompose complex work, execute in isolated containers, and run code review. The service owns domain logic, the HTTP API, VCS integration, `orc_jobs`, and worker pools.

## Pipeline (background jobs)

```text
transition (HTTP) → TICKETS_EVALUATION → DECOMPOSITION (COMPLEX)
                                    → TICKETS_EXECUTION → CODE_REVIEW
```

Repo setup and NAOKIFILE builds run in parallel tracks (`REPOSITORY_INITIALIZATION`, `NAOKIFILE_EVALUATION`). Each step has a flow doc under [flows/jobs/](flows/jobs/).

## Documentation map

| Topic | Doc |
|-------|-----|
| Layers, dependencies, adding a feature | [architecture/README.md](architecture/README.md) |
| Directory tree and package index | [architecture/layout.md](architecture/layout.md) |
| Modules, table prefixes, edge rules | [architecture/modules.md](architecture/modules.md) |
| Entities and status machine | [domain/README.md](domain/README.md) |
| Non-obvious rules in code | [domain/business-rules.md](domain/business-rules.md) |
| Postgres tables (module prefixes) | [reference/data-model.md](reference/data-model.md) |
| Ports and adapter implementations | [reference/ports-and-adapters.md](reference/ports-and-adapters.md) |
| Use-case package index | [reference/use-cases.md](reference/use-cases.md) |
| Job queue contract | [reference/job-queue.md](reference/job-queue.md) |
| Worker pool and handlers | [reference/workers.md](reference/workers.md) |
| Retries and error classification | [reference/error-handling.md](reference/error-handling.md) |
| End-to-end flows | [flows/README.md](flows/README.md) |
| HTTP API (OpenAPI) | [api.md](api.md) |
| E2E tests and route coverage | [presentation/service/](presentation/service/README.md) |
| Dev / staging / prod | [operations/environments.md](operations/environments.md) |
| Billing (Stripe, quotas, webhooks) | [operations/billing.md](operations/billing.md) |
| Fixture seeders | [operations/seeders.md](operations/seeders.md) |

## Glossary

| Term | Meaning |
|------|---------|
| **Account** | Human user (`idn_accounts`). Local PK: `id`. **`rid`** = RemoteId → `auth.users.id`. |
| **RemoteId** | External-system id (`rid`, `*_rid`). Not a Naoki FK — see [data-model](reference/data-model.md#remote-ids). |
| **Organization** | Multi-org boundary (`org_*`). Projects and membership live here. |
| **Project** | Code + directives under an org (`prj_*`). |
| **Ticket** | Unit of work with a status machine (`tkt_*`). |
| **Agent** | Worker identity; **Naoki** agent gates pipeline enqueue. |
| **Job** | Row in `orc_jobs` with `kind`, `payload`, retries, lock key, idempotency. |
| **Lock key** | At most one `RUNNING` log row per key (see [job-queue](reference/job-queue.md)). |
| **Idempotency** | One non-terminal row per key; duplicate enqueue returns the existing row. |
| **Port / adapter** | Interface in `core/ports/`; implementation in `adapters/`. |

## Things that surprise people

- **Workers are adapters** (`adapters/workers/`), not use cases — same role as HTTP handlers.
- **Use cases are grouped by domain**, not job name (`tickets/capabilities/ticketsevaluation/`, not `jobs/evaluation/`).
- **Transition to `TODO` may enqueue** inside the same transaction when the ticket is workable for Naoki.
- **Evaluations append `EVALUATED` rows to `tkt_events`** and update the ticket's effort and confidence.
- **Job row status is 3-state** (`QUEUED` / `RUNNING` / `FINISHED`); outcome detail is on `orc_job_logs`.
