# Seeders

Seeders provide reproducible fixture data for local and integration workflows.
They live outside the service runtime under `scripts/service/seed/` and are run
explicitly from the CLI.

## What seeders are for

- Bootstrapping demo/workbench org fixtures quickly.
- Keeping test and manual QA data shapes consistent.
- Re-seeding safely: sets are designed to be idempotent.

## Available sets

- `demo`: minimal org fixture for the UOne demo flow.
- `yasuilab`: Yasui SaaS demo org with the five `yasui-*` GitHub repos linked.
- `blocker-lab`: stages the Alajuela Kanban Board textual-reference blocker
  scenario on top of `workbench` (auto-runs `workbench` when tickets are
  missing). For manual QA of dependency preflight / IN_PROGRESS guard.
- `workbench`: multi-org fixture set used for workbench and intelligence
flows.

Run this to list registered sets:

```bash
go run -C scripts/service/seed . --list
```

## Usage

```bash
# Seed demo fixture data
go run -C scripts/service/seed . demo

# Seed Yasui SaaS demo (org + project + five yasui-* repo links)
go run -C scripts/service/seed . yasuilab

# Seed workbench fixture data
go run -C scripts/service/seed . workbench

# Stage Alajuela blocker detection QA (includes workbench when needed)
go run -C scripts/service/seed . blocker-lab
```

The seeder reads `INTERNAL__DATABASE_URLS__PRIMARY`, `EXTERNALS__SUPABASE__URL`, and
`EXTERNALS__SUPABASE__PUBLISHABLE_KEY` from the shell environment (via `.env` / `service-dotenv`).

### After a reset: enqueue NAOKIFILE evaluation for every linked repo

Workbench seeds **14** `vcs_links`. If you iterate on the
NAOKIFILE worker, you do **not** need to hand-create one queue row per repo.

From the repository root (with local Supabase DB running):

```bash
supabase db reset
go run -C scripts/service/seed . workbench
go run -C scripts/service/jobsgen . -only naokifile
```

`service-jobsgen` inserts rows with the same `idempotency`, `lock_key`, and
`payload` shape as the live link enqueue path
(`library/jobenqueue/naokifileevaluation`). Re-run safely: it skips repos that
already have a **QUEUED** or **RUNNING** job for that key.

Preview the plan first with `-dry-run`. Force re-enqueue after a succeeded build
with `-include-built`. See `scripts/service/jobsgen/README.md`.

### Smoke + registry local

El plan `.cursor/plans/` pide un **registry OCI local** y push real: con el stub ECS
no hay pull posible. Pon en tu `.env` (tras `docker compose up -d compose-registry` en
la raíz del repo):

- `INTERNAL__OCI__REGISTRY=127.0.0.1:11032` — destino donde **Docker del host** hace `push`
  (el `docker-compose.yml` en la raíz mapea **11032→5000**; en macOS el **5000** suele estar
  ocupado por AirPlay).
- `INTERNAL__OCI__IMAGE_BUILD_IMPL=localregistry`
- `INTERNAL__OCI__REPOSITORY_PREFIX=naoki/dev` (opcional)

Local runtime: Docker. Configura Docker Desktop con **insecure-registries**
para `127.0.0.1:11032` (Settings → Docker Engine) — sin eso `docker pull`
falla por mismatch HTTP/HTTPS. Push host == advertised host == el mismo
`127.0.0.1:11032`; ya no hay un guest VM con vista DNS distinta.

Mantén `docker` en el `PATH`; el adapter usa `docker build`, `docker push` y la
API HTTP del registry para obtener el digest del manifiesto (`ImageRef`).

Si **11032** también está ocupado: `REGISTRY_HOST_PORT=<puerto> docker compose up -d compose-registry`
en la raíz del repo y usa ese mismo puerto en `INTERNAL__OCI__REGISTRY`.

## Result data

What changes in the database after each set runs.

### `demo` result snapshot

- Creates or reuses one account (`user1@example.com`).
- Creates or reuses one organization (`UOne`) and one project (`UOne Project`).
- Creates or reuses one internal tracker (`UOne Tracker`).
- Creates or reuses the built-in `Naoki Fullstack` agent fixture.
- Creates or reconciles one demo ticket in `TO_DO`, assigned to the seeded agent.

### `blocker-lab` result snapshot

Prerequisite: `workbench` fixtures (applied automatically on first run if
Alajuela Kanban tickets are absent).

After apply:

- **Organization:** `Alajuela` (`alajuela@example.com`, password = email)
- **Project:** Kanban Board
- **Both peers:** auth design + auth rate limit → `TO_DO`
- **Dependent:** rate-limit ticket assigned to Naoki Fullstack
- **Job:** `TICKETS_EVALUATION` queued on the dependent (idempotent re-run)

**Automatic check (workers required)**

1. `go run -C scripts/service/seed . blocker-lab`
2. Start the service with `INTERNAL__JOBS__ENABLED=true` and a running job runtime.
3. When the evaluation worker picks up the job, the agent should call
   `naoki_create_relation` (`BLOCKED_BY`) after reading peers; the tool blocks the
   dependent (`BLOCKED` + `agentic=DEPENDENCY`) while the auth design ticket is still open.
4. When the blocker reaches `DONE`, cascade unblocks the dependent to `TO_DO` and
   re-enqueues `TICKETS_EVALUATION`.

Re-running `blocker-lab` clears the staged relation, restores TODO statuses,
and re-enqueues evaluation when no active job exists.

### `workbench` result snapshot

`workbench` seeds six city org fixtures and is self-sufficient after a clean
database reset (no manual install/OAuth bootstrap required before the seed).

It writes:

- one `vcs_installations` row for the pinned sandbox installation,
- fourteen `vcs_links` rows (disjoint partition; two of the 16 sandbox repos are disabled in the fixtures),
- six `vcs_user_identities` rows (one per seeded city user),
- fixture rows across `agents`, `accounts`, `organizations`, `projects`,
`ticket_trackers`, `tickets`, `ticket_labels`, `ticket_relations`,
and `directives`.

Org fixture/project inventory:


| Org       | Project count | Ticket count | Role                                   |
| --------- | ------------- | ------------ | -------------------------------------- |
| Osaka     | 2             | 11           | Workable demo org                      |
| Berlin    | 1             | 1            | Multi-org isolation QA                 |
| Vancouver | 2             | 7            | Auto sub-division scenarios            |
| Alajuela  | 2             | 9            | Blocker/dependency detection scenarios |
| Shanghai  | 2             | 8            | Decision framework scenarios           |
| Sydney    | 0             | 0            | Its only project is disabled           |


Totals:

- `9` projects
- `14` repository links
- `36` tickets — `26` start in `TO_DO`, `10` in `BACKLOG`

Status distribution is intentional, not uniform: tickets immediately
pickable by the `TICKETS_EVALUATION` job sit in `TO_DO`; tickets that are explicitly
`BLOCKED_BY` another, target an implicit dependency, or represent further-out
epics stay in `BACKLOG` so analyzer / inference flows can still see them but
`TICKETS_EVALUATION` does not pull them prematurely.

For the per-ticket expected evaluation outcome
(`AMBIGUOUS` / `DECOMPOSE` / `EXECUTE`) and the executability evidence
backing each row, see
[`evaluation-matrix.md`](./evaluation-matrix.md).

Data-shape notes:

- Repo links are disjoint across projects; no two seeded projects share a repo.
- Each project gets its own tracker (name derived from the org fixture prefix).
- Osaka is intentionally "workable": tickets are assigned to `Naoki Fullstack`
and includes a small seeded `BLOCKED_BY` graph.
- Analyzer-focused org fixtures are intentionally sparse: no agent assignment and
minimal pre-linked relations so intelligence flows can infer structure.
- Ticket bodies are grounded in the actual state of the 16 sandbox repos
(not published): 5 carry real code (bookmark-manager
PHP/Laravel 13, chatapp-backend Kotlin/Spring Boot 4, mcrs-auth-service
C#/.NET 4.7.2/Owin, mcrs-billing-service Python/Django,
mcrs-notifications-service Java/Spring) and the other 11 are README-only
stubs whose tickets describe the bootstrapping arc rather than fictional
edits.

## Idempotency model

Each set should be safe to run multiple times. Insert paths either:

- check for existing rows by natural key before insert, or
- use conflict-safe writes (for example, `ON CONFLICT DO NOTHING`) and then
reconcile canonical fields as needed.

## Important files

### Entrypoint and registration

- `scripts/service/seed/main.go`: CLI entrypoint; parses args and dispatches to
the selected registered set.
- `scripts/service/seed/internal/registry/registry.go`: set registry and
lookup/list behavior.

### Dependency wiring

- `scripts/service/seed/internal/wiring/wiring.go`: creates shared dependencies
(database connection, Supabase auth client) passed to seed sets.
- `scripts/service/seed/internal/supabaseauth/client.go`: Supabase signup/login client used by account seeders (direct Auth API, not gated by `INTERNAL__AUTH__*` HTTP flags).

### Blocker lab set

- `scripts/service/seed/internal/sets/blockerlab/seed.go`: orchestrator;
  runs `workbench` when Alajuela Kanban tickets are missing.
- `scripts/service/seed/internal/sets/blockerlab/scenarios.go`: textual
  reference scenario (auth design → rate limit).

### Demo set

- `scripts/service/seed/internal/sets/demo/seed.go`: demo set orchestrator.
- `scripts/service/seed/internal/sets/yasuilab/seed.go`: Yasui SaaS demo org,
  project, and five `yasui-*` repository links.
- `scripts/service/seed/internal/sets/demo/user.go`: demo account creation /
lookup.
- `scripts/service/seed/internal/sets/demo/agents.go`: inserts the built-in
agent fixture.
- `scripts/service/seed/internal/sets/demo/org_project_tracker.go`: creates
org, project, and tracker.
- `scripts/service/seed/internal/sets/demo/ticket.go`: creates/normalizes demo
ticket state.

### Workbench set

- `scripts/service/seed/internal/sets/workbench/seed.go`: workbench set
orchestration.
- `scripts/service/seed/internal/sets/workbench/fixtures.go`: org fixture/project
fixture catalog.
- `scripts/service/seed/internal/sets/workbench/repos.go`: repository
assignment and partition logic for fixture projects.
- `scripts/service/seed/internal/sets/workbench/apply.go`: persists workbench
fixture graph.
- `scripts/service/seed/internal/sets/workbench/types.go`: internal types for
fixture assembly.

### Tests and behavior guardrails

- `scripts/service/seed/main_test.go`: CLI/registration behavior checks.
- `scripts/service/seed/internal/sets/demo/seed_test.go`: demo idempotency and
canonical data behavior checks.
- `scripts/service/seed/README.md`: canonical seeder README for operational
detail and prerequisites.

