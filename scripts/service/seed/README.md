# service-seed

Reproducible fixture data for the service database. Each "set" is a
self-contained, idempotent collection of seeders under
[internal/sets/](internal/sets/). The service binary never links this
package — seeding is explicit and out-of-band.

## Available sets

- `demo` — the UOne demo tenant (plan 01). One user (`user1@example.com`),
  one organization (`UOne`), one project (`UOne Project`), one internal
  tracker (`UOne Tracker`), the built-in `Naoki Fullstack` agent, and one
  ticket in `TODO` assigned to that agent. Linking a real GitHub
  repository is done from the workbench, not the seed.

Run `go run -C scripts/service/seed . --list` to enumerate registered sets.

## Usage

```
# Seed the UOne demo tenant.
go run -C scripts/service/seed . demo

# Dry-list the registered sets.
go run -C scripts/service/seed . --list
```

`DATABASE_URL`, `SUPABASE_URL`, and `SUPABASE_PUBLISHABLE_KEY` are read from
the **ambient shell environment** — the same values the service itself uses.
Source them however you already do (direnv, `source
source/service/presentation/service/.env`, `supabase status -o env`, etc.).

Re-running a set against the same database is a no-op: every seeder checks
for existing rows (either a natural-key SELECT or `ON CONFLICT DO NOTHING`)
before inserting.

## Prerequisites

Per set:

### `demo`

- A running Supabase stack that the service's `DATABASE_URL`,
  `SUPABASE_URL`, and `SUPABASE_PUBLISHABLE_KEY` point at. `supabase start`
  in the repo root is the happy path.
- All migrations applied (the agents table is created in
  [supabase/migrations/20260425120105_create_agents_table.sql](../../../supabase/migrations/20260425120105_create_agents_table.sql)).

## Troubleshooting

- **"user already registered"** — expected on re-run. The seeder falls
  back to Login to fetch the existing user id.
- **Ticket already exists / agent already exists** — expected on re-run.
  The seeder refreshes status and assigned_agent_id to the demo's
  canonical values if a previous partial run left them drifted.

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
