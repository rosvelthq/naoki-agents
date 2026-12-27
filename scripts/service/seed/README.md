# service-seed

Reproducible fixture data for the service database. Each "set" is a
self-contained, idempotent collection of seeders under
[internal/sets/](internal/sets/). The service binary never links this
package — seeding is explicit and out-of-band.

## Available sets

- `demo` — the UOne demo org (plan 01). One user (`user1@example.com`),
  one organization (`UOne`), one project (`UOne Project`), one internal
  tracker (`UOne Tracker`), the built-in `Naoki Fullstack` agent, and one
  ticket in `TO_DO` assigned to that agent. Linking a real GitHub
  repository is done from the workbench, not the seed.
- `yasuilab` — Yasui SaaS demo. One user (`yasui@example.com`, password =
  email), organization `Yasui`, project `Yasui Platform`, and the five
  `naoki-private-repos/yasui-*` services linked (edge-gateway,
  identity-access, platform-operations, operations-console,
  customer-workspace). Last link is customer-workspace (browser entry).
  One `TO_DO` ticket assigned to Naoki Fullstack for opening a demo
  environment.
- `blocker-lab` — stages the Alajuela / Kanban Board **textual reference**
  blocker scenario and enqueues `TICKETS_EVALUATION` on the dependent ticket.
  Requires the workbench fixtures (runs `workbench` automatically when Alajuela
  tickets are missing). After apply:
  - both auth tickets → `TO_DO` (board stays on TODO)
  - dependent → Naoki Fullstack assigned + evaluation job queued
  Login: `alajuela@example.com` / password = email. With workers running, evaluation
  should call `naoki_create_relation` (`BLOCKED_BY`) after reading peers; the tool
  blocks the dependent (`BLOCKED` + `agentic=DEPENDENCY`) while the auth design ticket
  is open; when the blocker reaches `DONE`, cascade unblocks and re-enqueues evaluation
  on the dependent.
- `workbench` — six distinct city org fixtures used to drive end-to-end flows from
  the workbench against the ticket analysis features (blockers, sub-division,
  agent decisions).
    Each org fixture owns N projects; together the projects link 14 of the 16
    sandbox repos in a disjoint partition (no two projects share a repo).
    The set seeds 26 tickets in `TO_DO` and 10 in `BACKLOG`.
    - `osaka@example.com` / `Osaka` — workable demo org. Projects
      "Hours Logger" (the `nsb-hourslogger-frontend` + `-backend` pair, 9
      tickets) and "Personal Wiki" (`nsb-personal-wiki`, 2 tickets). Every
      ticket is assigned to the Naoki Fullstack agent so the workable rule
      picks them up; a few BLOCKED_BY relations are seeded so the
      dependency view has something to render.
    - `berlin@example.com` / `Berlin` — multi-organization isolation. Shares the
      project name "Hours Logger" with Osaka on purpose.
    - `vancouver@example.com` / `Vancouver` — IP-192 auto sub-division.
      Projects "Microservices Cluster" (the mcrs bundle:
      `nsb-mcrs-frontend|backend|billing-service|notifications-service`,
      5 tickets; `nsb-mcrs-auth-service` is disabled) and "Chat App" (`nsb-chatapp-frontend`
      + `-backend`, 2 cross-cutting epics). Tickets are unlinked (no agent,
      no relations) — analyzer must propose the sub-division.
    - `alajuela@example.com` / `Alajuela` — IP-191 blocker / dependency
      detection. Projects "Kanban Board" (the `nsb-kanban-frontend` +
      `-backend` pair, 7 tickets covering file overlap, concurrent
      migrations, peer full-name references, circular pair) and "Todo List"
      (`nsb-todolist-app`, 2 tickets with implicit ordering). Tickets are
      unlinked.
    - `shanghai@example.com` / `Shanghai` — IP-193 decision framework.
      Projects "Personal Notes" (`nsb-notes-app`, 6 tickets across L0..L3
      plus a precedent-lookup ticket; carries the `use-testify` and
      `no-new-deps-without-approval` directives) and "Expense Tracker"
      (`nsb-expense-tracker`, 2 build-vs-buy / sync-model decisions).
      Tickets are unlinked.
    - `sydney@example.com` / `Sydney` — IP-194 proactive blocker inference.
      Project "Bookmark Manager" (`nsb-bookmark-manager`, 7 tickets with
      hidden / inferred dependencies) is disabled, so the org is seeded empty.
  - **Ten extra collaborators** (city-named emails, password = email) join
    existing orgs as non-owner `org_members` and are assigned on
    `prj_members` with `admin` / `member` / `viewer` roles. Several users
    span two orgs (e.g. `nara@example.com` in Osaka + Vancouver,
    `minhang@example.com` in Shanghai + Osaka). Osaka-area: `sakai`, `kobe`,
    `nara`; Metro Vancouver: `burnaby`, `richmond`, `bondi`; Alajuela
    province: `atenas`, `grecia`, `richmond`; Shanghai districts: `pudong`,
    `minhang`, `bondi`.

Run `go run -C scripts/service/seed . --list` to enumerate registered sets.

## Usage

```
# Seed the UOne demo org.
go run -C scripts/service/seed . demo

# Seed Yasui SaaS demo (org + project + five yasui-* links).
go run -C scripts/service/seed . yasuilab

# Stage Alajuela blocker QA (runs workbench first when needed).
go run -C scripts/service/seed . blocker-lab

# Dry-list the registered sets.
go run -C scripts/service/seed . --list
```

`INTERNAL__DATABASE_URLS__PRIMARY`, `EXTERNALS__SUPABASE__URL`, and `EXTERNALS__SUPABASE__PUBLISHABLE_KEY` use the shell environment with values from `source/service/presentation/service/.env` applied on top.

Re-running reconciles fixture rows and can reset their fields or remove obsolete duplicates.

## Prerequisites

Per set:

### `demo`

- A running Supabase stack that the service's `INTERNAL__DATABASE_URLS__PRIMARY`,
  `EXTERNALS__SUPABASE__URL`, and `EXTERNALS__SUPABASE__PUBLISHABLE_KEY` point at. `supabase start`
  in the repo root is the happy path.
- All migrations applied (the `org_agents` table is created in
  [supabase/migrations/20260509055646_create_organizations_tables.sql](../../../supabase/migrations/20260509055646_create_organizations_tables.sql#L198)).

## Troubleshooting

- **"user already registered"** — expected on re-run. The seeder falls
  back to Login to fetch the existing user id.
- **Ticket already exists / agent already exists** — expected on re-run.
  The seeder refreshes ticket status and `tkt_ticket_agents` assignment
  to the demo's canonical values if a previous partial run left them drifted.

## Adding a new set

1. Create `internal/sets/<name>/` with a file that implements
   `registry.Set` (methods `Name() string` and
   `Seed(ctx, *wiring.Deps) error`) and calls `registry.Register` from
   `init()`.
2. Add a blank-import of the new package to [main.go](main.go) so the
   `init()` runs.
3. Document the set's prerequisites in this README.

Sets are expected to be idempotent: each row insert should either be
guarded by a natural-key SELECT or use `ON CONFLICT DO NOTHING`.

## Design notes

- The seeder has its own `go.mod` and does not import service packages.
  It talks to Supabase over HTTP and to Postgres over `pgx`. The
  trade-off: a handful of duplicated constants (agent id, email) vs. a
  pile of `replace` directives and a transitive dependency graph. The
  former is cheaper to maintain at this scale.
