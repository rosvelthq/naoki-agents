# Seeders

Seeders provide reproducible fixture data for local and integration workflows.
They live outside the service runtime under `scripts/service/seed/` and are run
explicitly from the CLI.

## What seeders are for

- Bootstrapping demo/workbench tenants quickly.
- Keeping test and manual QA data shapes consistent.
- Re-seeding safely: sets are designed to be idempotent.

## Available sets

- `demo`: minimal tenant for the UOne demo flow.
- `workbench`: multi-tenant fixture set used for workbench and intelligence
flows.

Run this to list registered sets:

```bash
go run -C scripts/service/seed . --list
```

## Usage

```bash
# Seed demo fixture data
go run -C scripts/service/seed . demo

# Seed workbench fixture data
go run -C scripts/service/seed . workbench
```

The seeder reads `DATABASE_URL`, `SUPABASE_URL`, and
`SUPABASE_PUBLISHABLE_KEY` from the shell environment.

## Result data

What changes in the database after each set runs.

### `demo` result snapshot

- Creates or reuses one account (`user1@example.com`).
- Creates or reuses one organization (`UOne`) and one project (`UOne Project`).
- Creates or reuses one internal tracker (`UOne Tracker`).
- Creates or reuses the built-in `Naoki Fullstack` agent fixture.
- Creates or reconciles one demo ticket in `TODO`, assigned to the seeded agent.

### `workbench` result snapshot

`workbench` seeds five city tenants and is self-sufficient after a clean
database reset (no manual install/OAuth bootstrap required before the seed).

It writes:

- one `vcs_installations` row for the pinned sandbox installation,
- sixteen `vcs_repository_links` rows (all sandbox repos, disjoint partition),
- five `vcs_user_identities` rows (one per seeded city user),
- fixture rows across `agents`, `accounts`, `organizations`, `projects`,
`ticket_trackers`, `tickets`, `ticket_labels`, `ticket_relations`,
and `directives`.

Tenant/project inventory:


| Org       | Project count | Ticket count | Role                                   |
| --------- | ------------- | ------------ | -------------------------------------- |
| Osaka     | 2             | 11           | Workable demo tenant                   |
| Vancouver | 2             | 6            | Auto sub-division scenarios            |
| Alajuela  | 2             | 9            | Blocker/dependency detection scenarios |
| Shanghai  | 2             | 8            | Decision framework scenarios           |
| Sydney    | 1             | 7            | Proactive blocker inference scenarios  |


Totals:

- `9` projects
- `16` repository links
- `41` tickets (all start in `BACKLOG`)

Data-shape notes:

- Repo links are disjoint across projects; no two seeded projects share a repo.
- One internal tracker is created per tenant organization and shared by that
tenant's projects.
- Osaka is intentionally "workable": tickets are assigned to `Naoki Fullstack`
and includes a small seeded `BLOCKED_BY` graph.
- Analyzer-focused tenants are intentionally sparse: no agent assignment and
minimal pre-linked relations so intelligence flows can infer structure.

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
- `scripts/service/seed/internal/supabaseauth/client.go`: Supabase
signup/login client used by account seeders.

### Demo set

- `scripts/service/seed/internal/sets/demo/seed.go`: demo set orchestrator.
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
- `scripts/service/seed/internal/sets/workbench/fixtures.go`: tenant/project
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

