# Service documentation

Start here if you are new to the service. This page is the map: what the service does, how the pieces fit, and where to go for each topic.

If you only have ten minutes, read this page and then [flows/ticket-evaluation.md](./flows/ticket-evaluation.md).

## What the service does

Naoki watches an issue tracker, picks up tickets assigned to its agent, and drives them through a pipeline: evaluate → (later) plan → implement → open a pull request. The service is the backend: it owns the domain (tickets, projects, orgs), the HTTP API, the GitHub integration, the job queue, and the worker pool that runs the AI pipeline inside isolated containers.

Today the pipeline implements **evaluation** end to end. Execution, decomposition, and code review are modeled (`job.Kind`) but not yet wired.

## Shape of the system (one picture)

```
  HTTP client / GitHub webhook
            │
            ▼
  ┌────────────────────────────────────────────────┐
  │  adapters/httpapi/platform    (inbound HTTP)   │
  └────────────────────────────────────────────────┘
            │  calls use cases
            ▼
  ┌────────────────────────────────────────────────┐
  │  core/application/usecases/*   (use cases)     │
  │  core/domain/*                 (business rules)│
  │  core/ports/*                  (interfaces)    │
  └────────────────────────────────────────────────┘
            │  outbound ports
            ▼
  ┌────────────────────────────────────────────────┐
  │  adapters/jobqueue/postgresql   ──► jobs table │
  │  adapters/repositories/*        ──► postgres   │
  │  adapters/vcsprovider/github    ──► GitHub API │
  │  adapters/llmclient/*           ──► DeepSeek…  │
  │  adapters/container/docker      ──► Docker     │
  │  adapters/gitworkspace/shell    ──► git CLI    │
  └────────────────────────────────────────────────┘

  adapters/workers/*  (inbound: polls job queue → calls use cases)
```

Two things drive the service from the outside: the **HTTP API** (users, the workbench UI, GitHub webhooks) and the **worker pool** (polls the job queue). Both are adapters. Both call use cases. Use cases never talk to HTTP, SQL, or GitHub directly — they go through ports.

## Map of this documentation

| If you want to… | Read |
|---|---|
| Understand the layering and where new code goes | [architecture.md](./architecture.md) |
| Learn the module partition, edge rules, and service vs use case | [modules.md](./modules.md) |
| Find a file by responsibility (what lives where) | [layout.md](./layout.md) |
| Learn the domain: tickets, projects, status machine | [domain.md](./domain.md) |
| Learn the hard business rules that are not obvious from the code | [business-rules.md](./business-rules.md) |
| See the database tables and how they relate | [data-model.md](./data-model.md) |
| Look up every port and its adapter implementations | [ports-and-adapters.md](./ports-and-adapters.md) |
| Find a use case package by domain | [use-cases.md](./use-cases.md) |
| Understand the worker pool and per-kind handlers | [workers.md](./workers.md) |
| Reason about retries, crash-class vs tool-class | [error-handling.md](./error-handling.md) |
| Understand fixture seeding and where sets live | [seeders.md](./seeders.md) |
| Trace a request or job end to end | [flows/](./flows/README.md) |
| Call the HTTP API | [api.md](./api.md) (points at the OpenAPI spec) |
| Run dev / staging / prod correctly | [environments.md](./environments.md) |

## Glossary

Terms used across the code and the rest of these docs.

| Term | Meaning |
|---|---|
| **Account** | A human user (email + Supabase identity). |
| **Organization** | A tenant. Accounts join orgs; projects live inside orgs. |
| **Project** | Groups repositories and directives under one org. |
| **Directive** | Per-project instruction for the AI (kind: `COMMAND`, `CONVENTION`, `RULE`, `WORKFLOW`, `GUIDE`). |
| **Ticket tracker** | Source of tickets for a project. Naoki creates one internal tracker per project; external trackers (GitHub Issues) plug in via the same shape. |
| **Ticket** | The unit of work. Lives in a tracker, has a status machine, can have threads, labels, blockers, and a parent. |
| **Agent** | A worker identity that tickets can be assigned to. The **Naoki agent** is special: only tickets assigned to it get picked up. |
| **Evaluation** | First phase of the pipeline. Reads the repo, decides verdict + complexity + confidence, writes a `ticket_evaluations` row. Append-only. |
| **Job** | A unit of background work in the queue. Has a `kind`, `payload`, retries, lock key, idempotency key. |
| **Lock key** | String on a job that prevents two jobs with the same key from running at the same time. Used to serialize work per-project or per-ticket. |
| **Idempotency key** | String that is unique among non-terminal jobs. Same trigger cannot enqueue a duplicate while one is still running. |
| **VCS installation** | A GitHub App installation on a user or org. One token per installation. |
| **Repository link** | A GitHub repo attached to a Naoki project. Evaluation clones these. |
| **Port** | Go interface in `core/ports/`. Inbound = use cases; outbound = external dependencies (DB, GitHub, LLM…). |
| **Adapter** | Implementation of a port in `adapters/`. Two kinds: **driving** (HTTP, workers) which call into the core, and **driven** (Postgres, GitHub, LLM) which the core calls out to. |

## Things that surprise people

- **Workers are adapters, not use cases.** They live under `adapters/workers/` and do exactly what the HTTP layer does: parse an input (a claimed job), call a use case, translate the result. No business logic in workers.
- **Use cases follow domain names, not job names.** Evaluation is under `usecases/tickets/evaluation/`, not `usecases/jobs/evaluation/`. The fact that evaluation runs as a job is an implementation detail of the driving adapter.
- **Transitioning a ticket to `TODO` may enqueue a job.** The transition use case itself calls the enqueue use case, inside the same transaction, but only if the ticket is "workable for Naoki" (assigned to the Naoki agent and the project has at least one repo link). Otherwise the transition still succeeds and no job is enqueued.
- **Evaluations are append-only.** Each run writes a new `ticket_evaluations` row with `source_ref = jobID`. There is no "the current evaluation" — you read the latest row.
- **Status cascades are synchronous.** When a ticket becomes `DONE`, its dependents and parent update in the same transaction. Depth is capped at 10.
- **Containers are per-job and single-use.** A fresh container is created per evaluation, the cloned workspace is mounted read-only, the evaluation runs, and the container is torn down. A reaper sweeps orphans on schedule. Local runtime: Docker; production runtime: ECS.
