# Data model

Postgres schema under `supabase/migrations/`. Tables use **module prefixes** (`idn_`, `org_`, `prj_`, `tkt_`, `thr_`, `vcs_`, `wsp_`, `orc_`, `bil_`, `stg_`, `apv_`) — see [architecture/modules.md](../architecture/modules.md).

Migrations are authoritative for columns and indexes; this page is the mental map.

## RemoteId (`rid` / `*_rid`)

Naoki uses two identifier classes:

| Class | Columns | Meaning |
|-------|---------|---------|
| **Local id** | `id`, `*_id` (UUID FK) | Naoki row identity — PK or FK to another Naoki table |
| **RemoteId** | `rid`, `*_rid` | ID in an **external** system — **not** a Postgres FK to Naoki |

Canonical comment block: `20260509055632_create_identity_tables.sql`. In app code and SQL: join organizational data on **`id`**; match Auth, webhooks, and provider APIs on **`rid` / `*_rid`**.

| Column | Table | External system | Typical use |
|--------|-------|-----------------|-------------|
| `rid` | `idn_accounts` | Supabase `auth.users.id` | Account sync; `current_account_id()` maps `auth.uid()` → `idn_accounts.id` via `rid` |
| `installation_rid` | `vcs_installations` | GitHub App installation id (string) | Upsert with `provider` |
| `account_rid` | `vcs_identities` | GitHub user id (numeric) | OAuth identity upsert |
| `account_rid` | `vcs_installations` | GitHub account id (numeric) | Installation metadata |
| `product_rid`, `price_rid` | `bil_plans` | Stripe Product / Price ids | Catalog mapping; never a Naoki FK |
| `customer_rid`, `subscription_rid` | `bil_subscriptions` | Stripe Customer / Subscription ids | Checkout, Portal, webhooks |
| `event_rid` | `bil_webhook_events` | Stripe Event id | Webhook idempotency claim |

Port methods named `*RID` (e.g. `GetByInstallationRID`) resolve **RemoteId**, not Naoki UUID.

VCS **installation** and **repository** rows are **platform-scoped** (no `organization_id`); **organization-scoped** isolation starts at `vcs_links` → `prj_projects.organization_id`.

## Topology

```text
idn_accounts ──┬── org_members ── org_organizations
               │                      │
               │                      ├── thr_threads ── thr_messages ── thr_message_attachments
               │                      │       └── thr_ticket_threads ── tkt_tickets (optional attach)
               │                      │
               │                      ├── org_directives
               │                      ├── prj_projects ── prj_members
               │                      │       │
               │                      │       ├── tkt_trackers ── tkt_tickets ─┬── tkt_labels, tkt_relations
               │                      │       │                              └── tkt_events
               │                      │       ├── wsp_variables,
               │                      │       │     wsp_ticket_variable_overlays
               │                      │       └── vcs_links ── vcs_repositories
               │                      │
               └── vcs_identities     vcs_installations
                                      └── bil_subscriptions ── bil_plans
                                          └── bil_entitlement_overrides
                                          └── bil_webhook_events

orc_jobs ── orc_job_logs
orc_environments ── orc_environment_endpoints
orc_llm_usage_turns ── orc_llm_usage_messages ── orc_llm_usage_message_calculations
                                               └── orc_llm_usage_message_effective (view)
orc_llm_usage_plates
wsp_image_builds, wsp_naokifiles, wsp_mcp_*  (workspace module)
```

## Core tables (by module)

| Module | Tables | Role |
|--------|--------|------|
| Identity | `idn_accounts` | Human users; `rid` = RemoteId → Supabase Auth. |
| Organizations | `org_organizations`, `org_members`, `org_roles`, `org_permissions`, `invite_tokens`, `org_directives` | Organization isolation, RBAC, and directives. Directives are unique by organization and name and can target projects, agents, repositories, globs, and job kinds. |
| Projects | `prj_projects`, `prj_members`, `prj_roles`, … | Projects under an org. |
| Tickets | `tkt_trackers`, `tkt_tickets` (`kind`, active runtime prefs), `tkt_ticket_members`, `tkt_session_state`, `tkt_*` children (not threads) | Ticket aggregate, interactive sessions, evaluations. |
| Threads | `thr_threads`, `thr_ticket_threads`, `thr_messages`, `thr_message_attachments`, `thr_thread_members` | Org-scoped conversations; optional ticket attach via `thr_ticket_threads`. Types: DISCUSSION, CHAT, SYSTEM, ASSISTANT. Message image attachments link `thr_messages` → `stg_objects`. |
| VCS | `vcs_installations`, `vcs_identities`, `vcs_repositories`, `vcs_links`, `vcs_templates` | GitHub App, repos, project links. |
| Workspace | `wsp_variables`, `wsp_ticket_variable_overlays`, `wsp_image_builds`, `wsp_naokifiles`, `wsp_mcp_servers`, `wsp_mcp_server_connections`, `wsp_mcp_server_projects` | Per-repo variables (`value_target` + `sensitive` store shape), ticket overlays; NAOKIFILE artifacts; org MCP catalog. |
| Orchestrator | `orc_jobs`, `orc_job_logs`, `orc_environments`, `orc_environment_endpoints`, `orc_llm_usage_turns`, `orc_llm_usage_messages`, `orc_llm_usage_message_calculations`, `orc_llm_usage_plates` | Background job queue; ticket-scoped web environments; raw LLM metering, append-only priced calculations, and correction-aware projections. `orc_llm_usage_message_effective` selects the latest append. |
| Billing | `bil_plans`, `bil_subscriptions`, `bil_entitlement_overrides`, `bil_webhook_events` | Package catalog, one subscription per org, entitlement overrides, webhook event ids (no payload). `*_rid` columns are Stripe RemoteIds, not FKs. |
| Storage | `stg_buckets`, `stg_objects` | Image object metadata (bytes in Supabase Storage). Cross-cutting infra — see [architecture/modules.md](../architecture/modules.md#storage-stg_). |
| App vars | `apv_entries`, `apv_loaders`, `apv_llm_models` (`supports_vision`), `apv_llm_model_pricings`, `apv_usd_conversions`, `apv_usd_credits` | SQL-generated dotenv matrix plus the mutable model, pricing, FX, and USD-credit catalog. Cross-cutting infra — see [architecture/modules.md](../architecture/modules.md#app-vars-apv_). |

Legacy unprefixed names (`accounts`, `jobs`, …) appear only in older docs — the live schema uses prefixes above.

## Conversation messages (`thr_messages`)

Conversation history is a flat, position-ordered stream. Each row has one of
four types: `user`, `assistant`, `tool_result`, or `event`. One assistant row
contains the response text, reasoning metadata, and all tool calls for that
provider response; tool results arrive as later rows and pair to calls through
`tool_call_id`.

`position` is the authoritative history order. A null position means the row
is queued and not yet visible to the agent; publishing assigns both its
position and `published_at`. Rows from one agent turn share `turn_id`, while
`account_id`, `agent_id`, and `parent_message_id` carry authorship and reply
relationships.

The `payload` JSON has versioned `view` and optional `llm` members. `view` is
safe for public APIs and survives retention. `llm` contains provider replay
data such as raw tool arguments, full results, reasoning, and signatures; it
never leaves through `/v2` and redaction removes it without deleting the row.
Attachments remain normalized in `thr_message_attachments` rather than being
duplicated in the payload.

## Storage (`stg_`)

Single-file images (account avatar, org logo, agent avatar, thread message attachments). `stg_buckets` catalogues physical Supabase Storage buckets; `stg_objects` holds per-object metadata (the bytes live in Storage under `object_key`). Buckets are private; reads are served as short-lived signed URLs.

| Scope | `storage_name` |
|-------|----------------|
| `PLATFORM` | `plt_{slug}` (MVP: `plt_public`) |
| `ORGANIZATION` | `org_{organization_id}` (one per org, provisioned in the create-org tx) |

**Object pointers** (each subject carries one `*_object_id` column referencing `stg_objects`):

| Column | FK target | Notes |
|--------|-----------|-------|
| `idn_accounts.avatar_object_id` | `stg_objects(id)` | Loose FK; the identity use case enforces the object lives in `plt_public`. |
| `org_organizations.logo_object_id` | `stg_objects(organization_id, id)` | Composite FK → same-org isolation. |
| `org_agents.avatar_object_id` | `stg_objects(organization_id, id)` | Composite FK → same-org isolation. |
| `thr_message_attachments.(organization_id, object_id)` | `stg_objects(organization_id, id)` | Link table (not a column on `thr_messages`); `ON DELETE RESTRICT` so the reaper cannot drop live attachments. Unique on `object_id` (single-use upload). |

These pointer FKs default to `NO ACTION`, so a referenced `stg_objects` row cannot be deleted — the reaper relies on this to skip live objects without a cross-module join.

## `orc_jobs` / `orc_job_logs`

**`orc_jobs`** — one row per logical job; cycles `QUEUED` → `RUNNING` → (`QUEUED` on retry) → `FINISHED`.

Notable columns: `idempotency` (required), `kind`, `payload` (jsonb), `lock_key`, `attempt`, `max_attempts`, `priority`, `claimable_at`, `expires_at`, `last_activity_at`, `result` (jsonb).

**`orc_job_logs`** — append-only operational history per claim (statuses: `RUNNING`, `SUCCEEDED`, `FAILED`, `SNOOZED`, `UNWORKABLE`, `EXPIRED`, `CANCELLED`).

Indexes and claim semantics: [job-queue.md](./job-queue.md). Migration: `20260509055816_create_orchestrator_tables.sql`.

## Ticket evaluation

Evaluation apply updates `tkt_tickets.effort` and `confidence` and appends an `EVALUATED` event to `tkt_events`. It can enqueue `TICKETS_EXECUTION` or `DECOMPOSITION` when eligible.

## Row-level security

Deny-all RLS may appear in migrations. Organization isolation and authorization: Go API (`orgMw`, org-scoped repositories).

## Finding migrations

One file per domain module plus separate seeds:

```text
supabase/migrations/
  20260509055600_install_polyfills_and_utils.sql
  20260509055632_create_identity_tables.sql
  20260509055646_create_organizations_tables.sql
  20260509055650_create_storage_tables.sql
  20260509055713_create_projects_tables.sql
  20260509055725_create_vcs_tables.sql
  20260509055730_create_tickets_tables.sql
  20260509055746_create_workspaces_tables.sql
  20260509055816_create_orchestrator_tables.sql
  20260509055830_create_chat_tables.sql
  20260512202948_reference_rbac_roles_permissions.sql
  20260527060929_configure_realtime_broadcast_policies.sql
```

Naming: `create_{module}_tables.sql` (DDL) · `reference_*.sql` (catalog INSERTs) · `configure_*.sql` (platform wiring: Realtime policies, helpers). Edit the module file for schema changes — do not add delta migrations unless the team explicitly wants a new CLI-generated file.
