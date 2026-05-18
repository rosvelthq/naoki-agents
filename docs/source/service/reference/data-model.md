# Data model

Postgres schema under `supabase/migrations/`. Tables use **module prefixes** (`idn_`, `org_`, `prj_`, `tkt_`, `vcs_`, `wsp_`, `orc_`) — see [architecture/modules.md](../architecture/modules.md).

Migrations are authoritative for columns and indexes; this page is the mental map.

## Topology

```text
idn_accounts ──┬── org_members ── org_organizations
               │                      │
               │                      ├── prj_projects ── prj_members
               │                      │       │
               │                      │       ├── tkt_trackers ── tkt_tickets ─┬── tkt_labels, tkt_relations
               │                      │       │                              ├── tkt_threads ── tkt_messages
               │                      │       │                              └── tkt_events, evaluations
               │                      │       ├── wsp_directives, wsp_envs, wsp_secrets
               │                      │       └── vcs_links ── vcs_repositories
               │                      │
               └── vcs_identities     vcs_installations

orc_jobs ── orc_job_logs
wsp_image_builds, wsp_naokifiles  (workspace module)
```

## Core tables (by module)

| Module | Tables | Role |
|--------|--------|------|
| Identity | `idn_accounts` | Human users (Supabase link). |
| Organizations | `org_organizations`, `org_members`, `org_roles`, `org_permissions`, `invite_tokens` | Tenancy and RBAC. |
| Projects | `prj_projects`, `prj_members`, `prj_roles`, … | Projects under an org. |
| Tickets | `tkt_agents`, `tkt_trackers`, `tkt_tickets`, `tkt_*` children | Ticket aggregate, threads, evaluations. |
| VCS | `vcs_installations`, `vcs_identities`, `vcs_repositories`, `vcs_links`, `vcs_templates` | GitHub App, repos, project links. |
| Workspace | `wsp_envs`, `wsp_secrets`, `wsp_directives`, `wsp_image_builds`, `wsp_naokifiles` | Runtime config and NAOKIFILE artifacts. |
| Orchestrator | `orc_jobs`, `orc_job_logs` | Background job queue. |

Legacy unprefixed names (`accounts`, `jobs`, …) appear only in older docs — the live schema uses prefixes above.

## `orc_jobs` / `orc_job_logs`

**`orc_jobs`** — one row per logical job; cycles `QUEUED` → `RUNNING` → (`QUEUED` on retry) → `FINISHED`.

Notable columns: `idempotency` (required), `kind`, `payload` (jsonb), `lock_key`, `attempt`, `max_attempts`, `priority`, `claimable_at`, `expires_at`, `result` (jsonb).

**`orc_job_logs`** — append-only operational history per claim (statuses: `RUNNING`, `SUCCEEDED`, `FAILED`, `SNOOZED`, `UNWORKABLE`, `EXPIRED`, `CANCELLED`).

Indexes and claim semantics: [job-queue.md](./job-queue.md). Migration: `20260509055816_create_orchestrator_tables.sql`.

## Ticket evaluation

`tkt_evaluations` (or equivalent in migrations) is **append-only**. `tkt_tickets.confidence` / `complexity` mirror the latest evaluation for reads.

## Row-level security

RLS is enabled with deny-all defaults on many tables; the application enforces tenancy via `orgMw` today. Future policies will align with `org_members`.

## Finding a migration

```bash
ls supabase/migrations/
```

Files are grouped by module in the `20260509*` batch (`create_identity_tables`, `create_organizations_tables`, …).
