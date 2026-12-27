# Modules

> **Status — in transition.** Module table, edge rules, and anti-patterns below remain authoritative. **Use case path depth** (`resources/` / `capabilities/` / `{subject}/`) and service placement → [rules/usecases/](../rules/usecases/) (RUC-01) and [rules/services/](../rules/services/) (RSC-01). Steps that say `usecases/<module>/<verb>/` or `services/<name>/` describe **legacy layout** on `main`.

The service is partitioned into **9 modules**. Each module owns a set of use cases, a table prefix, and (where needed) a service for cross-module coordination.

## Why modules

Without modules, every use case package is a peer of every other — the directory tree says nothing about which concepts relate. Modules group related use cases so the structure matches the domain model. They also carry the edge rules: what can call what, and what can join what.

## Module table

| Module | Table prefix | What it owns |
|--------|-------------|--------------|
| **Identity** | `idn_` | Accounts, sessions, OTP, JWT verification — "who am I", not organization scoping. **`idn_accounts.rid`** = RemoteId → Supabase Auth (`auth.users.id`). |
| **Organizations** | `org_` | Organization CRUD, membership, role matrix |
| **Projects** | `prj_` | Projects, directives, per-repository variables (HTTP `resources/variables`; tables `wsp_*`), runtime resolve / declared-requirements |
| **Tickets** | `tkt_` | Trackers, tickets (incl. `kind` / session state / runtime prefs), labels, relations, agents, evaluations — plus the full pipeline: evaluation, execution, decomposition, code review. **Does not own thread storage** (see Threads). |
| **Threads** | `thr_` | Org-scoped threads/messages (`thr_threads`, `thr_messages`, `thr_ticket_threads`, …). Ticket attach is optional via link table. |
| **VCS** | `vcs_` | Installations, OAuth identities, repositories, repo→project links, agent workspace steps (prepare/commit/push/cleanup), webhook handlers |
| **Workspace** | `wsp_` | Variables store (`wsp_variables` + ticket overlays), MCP catalog, NAOKIFILE resolution + drafts, image builds + smoke, container bootstrap + shell steps, propose (LLM drafter) |
| **Orchestrator** | `orc_` | Job queue (`orc_jobs` + `orc_job_logs`) and ticket-scoped environments (`orc_environments` + endpoints) |
| **Billing** | `bil_` | Package catalog (`bil_plans`), one subscription per organization (`bil_subscriptions`), entitlement overrides (`bil_entitlement_overrides`), webhook event dedupe (`bil_webhook_events`). Behavior is resolved by package dimensions and overrides — never `plan == "pro"`. |

AIGateway and Logging are cross-cutting — ports + adapters only, no tables, no module directory.

## Storage (`stg_`)

Storage is cross-cutting infra, **not** a domain module. It owns two tables
(`stg_buckets`, `stg_objects`), the `ObjectStore` / `BucketRepository` /
`ObjectRepository` ports, the Supabase `objectstore` adapter, and the
`services/storage/objectstorage` service — but **no use case module of its own**.
The product use cases that store images live in the modules that own the subject:
account avatars under `identity/resources/avatars/*`, org logos and agent avatars
under `organizations/resources/{logos,agentavatars}/*`. Each subject carries one
`*_object_id` pointer column (see
[../reference/data-model.md#storage-stg_](../reference/data-model.md#storage-stg_)).
An idempotent background reaper reclaims orphaned objects.

## App vars (`apv_`)

App vars are cross-cutting infrastructure backed by a small domain model in `core/domain/appvars`. The model owns one immutable in-memory revision containing both the dotenv matrix and the typed model/pricing/FX/USD-credit catalog; `env.GetString` is only its presentation facade. The PostgreSQL adapter reads every registered loader and every typed table in one read-only `REPEATABLE READ` transaction, and `services/configuration/appvarsreload` serializes reloads before one atomic publish. Catalog rows are mutable configuration. Every priced message records the pricing, conversion, and USD-credit IDs used, while the Orchestrator recalculation use case appends a new computed record; catalog misses are stored as `unpriced` for reconciliation. Reload happens before runtime wiring at boot, at the top of each UTC hour, and through `POST /internal/appvars/reload`.

## Edge rules

These rules keep modules from collapsing into a distributed monolith.

### 1. No cross-module SQL joins

If module A needs data owned by module B, go through B's service or repository port. Never join across table prefixes.

### 2. `usecase → service → port`

A use case can call a service. A use case cannot call another use case directly. If two use cases need the same logic, extract it into a service.

### 3. One migration per module

Not one migration per table. When you add a table to Tickets, add it to the Tickets migration file. When you add a new module, create one migration for all its tables.

### 4. Workers are adapters, not use cases

Worker handlers live in `adapters/workers/{kind}/`. They call use cases — they never contain business logic. See [../reference/workers.md](../reference/workers.md).

### 5. FK targets are the shared identities

Foreign keys may only reference: `idn_accounts`, `org_organizations`, `prj_projects`, `vcs_repositories`. These are the "shared identity" tables that span modules.

### 6. RemoteId vs local `id`

**`id`** (UUID) is the Naoki row key. **`rid` / `*_rid`** is a RemoteId in an upstream system (Auth, GitHub, …) — never treat it as a FK to another Naoki table. Full column map: [../reference/data-model.md#remote-ids](../reference/data-model.md#remote-ids).

## Directory shape

```
core/application/
├── usecases/
│   ├── identity/        capabilities/authentication/{signin,signup}, otp/{send,verify}
│   │                    + services/authprovision (first-login provisioning)
│   ├── organizations/   resources/organizations/*, resources/members/*, resources/invites/*, resources/roles/list; capabilities/invites/accept
│   ├── projects/        resources/projects/*, resources/members/*, resources/variables/*,
│   │                    resources/mcpservers/*, capabilities/backlog/*; directives/* (legacy);
│   │                    projecterrs
│   ├── tickets/         resources/*; capabilities/ticketsevaluation/*, ticketsexecution/*,
│   │                    decomposition/*, codereview/*
│   ├── vcs/             resources/{installations,links,repositories,setups}/*;
│   │                    capabilities/{installations,oauth,repositoryinitialization,webhooks}/*
│   ├── workspace/       resources/drafts/persist;
│   │                    capabilities/{environments,images,naokifile,nscript,repository,runtime,yaml}/*
│   ├── chat/            resources/conversations/*, resources/messages/*,
│   │                    capabilities/messages/send/*
│   ├── billing/         resources/{plans,entitlements,subscriptions}/*;
│   │                    capabilities/{checkout,portal,webhooks,seatsync}/*
│   ├── slack/           oauth/{start,complete}, status, disconnect
│   ├── outbound/        check, sendemail
│   └── orchestrator/    resources/environments/*;
│                        capabilities/{environments,llmusage}/*
└── services/
    ├── billing/         entitlements (Snapshot/Check) + subscriptions (Ensure/Apply/Sync)
    ├── chat/
    │   └── assistantreads/  Org-scoped read-only agent-loop tools for Assistant Chat
    ├── projects/        RuntimeResolver + declared-requirements aggregation
    ├── ticketmove/      Ticket moves, cascades, evaluation enqueue, outbound check
    ├── workspace/       NAOKIFILE blob resolver
    ├── jobdispatch/     JobDispatchService (enqueue via library/jobenqueue)
    ├── authprovision/   First-login account + org provisioning
    └── logging/         Logger group builders
```

Full tree with every leaf package is in [../reference/use-cases.md](../reference/use-cases.md).

## Service vs use case

Most things are use cases. A use case is a single operation triggered by a driving adapter (HTTP handler, webhook, worker). It has one caller, one `Execute` method, five files (`{prefix}_{command,execute,response,test,usecase}.go`).

A service exists when **two or more consumers** need the same logic and putting it in a use case would cause usecase→usecase coupling across module boundaries.

Decision checklist:

| Question | If yes |
|----------|--------|
| Does only one caller need this? | Use case |
| Do multiple callers need it, and they're in the same module? | Use case (or consider a helper) |
| Do multiple callers in **different modules** need it? | Service |
| Is it coordination logic between modules? | Service |
| Is it reusable domain logic (state machine, resolver, job enqueue)? | Service |

The 5 service extractions from the modularization were driven by this checklist:

- **`services/ticketmove`** — ticket moves, cascades, and evaluation enqueue are shared by HTTP transition and repo-link paths
- **`services/workspace`** — the blob resolver is called by `evaluate_repo` AND by the worker handler directly (cross-module)
- **`services/jobdispatch`** — enqueue is called by link/push/transition paths and ticket pipelines via `library/jobenqueue/<kind>/JobRequest`
- **`services/projects`** — runtime env resolution is called by evaluation AND execution (cross-module)

## Adding a new module

1. Create the directory: `core/application/usecases/<name>/`
2. Create one migration file for all the module's tables, using the module prefix
3. Add use case packages under the module directory
4. If multiple modules will call the same logic, add a service under `core/application/services/<name>/`
5. Add repository ports in `core/ports/output/` and implementations in `adapters/repositories/`
6. Wire adapters in `presentation/service/internal/bootstrap/wire/` or `composition/`

## Adding to an existing module

1. Add the use case package under the module's directory: `usecases/<module>/{resources|capabilities}/{subject}/{usecase}/`
2. If the use case needs a new table, add it to the module's migration file — do not create a new migration file
3. If the use case introduces logic that other modules will call, extract it into a service at the same time

## LIMIT-REPOS (Assistant Chat)

`ticketcontext.Repos` bundles ticket/project/event repositories for **job** naoki loaders. `services/chat/assistantreads` injects explicit ports but may still assemble `Repos` privately when calling those loaders. That shim is not the chat org-scope model (org scope = `organizationID` per request). Follow-up: refactor `ticketcontext` to accept discrete ports, migrate callers, delete `Repos`.

## Anti-patterns

**Don't call a use case from another use case.** If you're importing one use case package from another, stop — extract a service.

**Don't join across table prefixes in SQL.** If a query needs `tkt_*` data and `prj_*` data, make two queries or go through the service layer.

**Don't create a service preemptively.** A service with one caller is just a use case with extra steps. Wait for the second caller.

**Don't put worker logic in use cases.** Workers call use cases. If a worker contains an `if` that affects behavior, that `if` belongs in the use case — the worker should only translate "a job arrived" into "run this use case."
