# Data model

Every table in `supabase/migrations/`, what it holds, and how it connects. Use this page as the map; read individual migrations for column types and indexes.

Naming is boring on purpose: tables are plural snake_case, primary keys are `id` (uuid), foreign keys are `<thing>_id`. Every table has `created_at`; most have `updated_at`.

## Topology

```
accounts  ─┬──◄─  account_organizations  ─►─┬─  organizations
           │                                │
           │                                ├─  projects
           │                                │     │
           │                                │     ├──  ticket_trackers
           │                                │     │       │
           │                                │     │       └──  tickets ─┬──  ticket_labels
           │                                │     │                     ├──  ticket_relations (self-join)
           │                                │     │                     ├──  ticket_threads ── ticket_thread_messages
           │                                │     │                     ├──  ticket_evaluations
           │                                │     │                     └──  assigned_agent_id ─►  agents
           │                                │     │
           │                                │     ├──  directives
           │                                │     └──  vcs_repository_links ─►  vcs_installations
           │                                │
           └──  vcs_user_identities         └──  vcs_installations  (tenant-agnostic; linked via vcs_repository_links)

jobs  (queue; payload references tickets by id via jsonb)
```

## Tables

### `accounts` — human users
Columns: `id`, `email` (unique), `supabase_id` (unique; link to Supabase `auth.users`), timestamps.

One row per human. Created on first sign-up or first JWT we successfully validate.

### `organizations` — tenants
Columns: `id`, `name`, timestamps.

### `account_organizations` — membership
Columns: `account_id`, `organization_id`, `role`, `created_at`. PK `(account_id, organization_id)`.

Used by the `orgMw` HTTP middleware to check whether the authenticated account can access a given org's resources.

### `projects` — code projects inside an org
Columns: `id`, `organization_id`, `name`, timestamps.

### `agents` — worker identities
Columns: `id`, `name`, `type`, timestamps.

Small, slowly growing table. The row with `type = 'naoki'` is the special one: only tickets assigned to its id enter the evaluation pipeline.

### `ticket_trackers` — sources of tickets for a project
Columns: `id`, `project_id`, `external_id`, `external_type`, timestamps.

Naoki creates a default internal tracker per project. External trackers (GitHub Issues) register here too, keyed by `external_id`.

### `tickets`
Columns: `id`, `ticket_tracker_id`, `status`, `substatus`, `name`, `description`, `priority` (int, default 1), `confidence` (0..100, set by AI), `complexity` (`SIMPLE|STANDARD|COMPLEX`, set by AI), `creator_account_id` (nullable), `assigned_agent_id` (nullable → `agents.id`), `due_date` (nullable), timestamps.

`confidence` and `complexity` are mirrors of the latest `ticket_evaluations` row for fast reads — written by the evaluation `apply` use case.

### `ticket_labels`
Columns: `id`, `ticket_id`, `name`, `color`, `created_at`.

### `ticket_relations`
Columns: `id`, `from_ticket_id`, `to_ticket_id`, `type` (`CHILD_OF|BLOCKED_BY`), `created_at`. Unique on `(from_ticket_id, to_ticket_id, type)`.

Self-join on `tickets`. `CHILD_OF` means "`from` is a child of `to`"; `BLOCKED_BY` means "`from` is blocked by `to`". The cascade rules in `TransitionService` use both.

### `ticket_threads`
Columns: `id`, `ticket_id`, `type` (`DISCUSSION|WORKLOG|REVIEW|SYSTEM|CHAT`), `created_at`.

A ticket can have many threads of any type. `WORKLOG` is what the agent writes to; `DISCUSSION` is for humans; `SYSTEM` is for audit entries.

### `ticket_thread_messages`
Columns: `id`, `thread_id`, `author_type` (`USER|AGENT|SYSTEM`), `content`, `created_at`.

### `ticket_evaluations` — append-only
Columns: `id`, `ticket_id`, `verdict` (`AMBIGUOUS|COMPLEX|MEDIUM_OR_LOWER`), `complexity` (nullable), `confidence`, `summary`, `reasoning`, `source` (`evaluation|human`), `source_ref` (opaque, usually a job id), `created_at`.

Never updated. To see the latest evaluation, order by `created_at DESC LIMIT 1`.

### `directives` — per-project AI instructions
Columns: `id`, `project_id`, `kind` (`COMMAND|CONVENTION|RULE|WORKFLOW|GUIDE`), `name`, `content`, `apply_rules` (jsonb, currently unused), timestamps. Unique on `(project_id, kind, name)`.

### `vcs_installations` — GitHub App installations (tenant-agnostic)
Columns: `id`, `provider` (`GITHUB|GITLAB|BITBUCKET`), `external_id` (provider installation id), `account_id` (provider-native account id, int8), `account_login`, `account_type` (`User|Organization`), `status` (`active|suspended|deleted`), `installed_by_user_id` (nullable → `accounts.id`), timestamps.

Not scoped to a Naoki org. The tenant-aware link is `vcs_repository_links`.

### `vcs_user_identities` — a Naoki account's GitHub identity
Columns: `id`, `account_id` (→ `accounts.id`), `provider`, `external_id` (int8, GitHub user id), `external_login`, timestamps.

Populated by the GitHub user-OAuth flow. Separate from installations.

### `vcs_repository_links` — repos attached to a Naoki project
Columns: `id`, `organization_id`, `project_id`, `provider`, `installation_id` (→ `vcs_installations.id`), `repo_id` (int8, provider repo id), `repo_full_name` ("owner/repo"), `default_branch` (default `main`), `created_by_user_id`, timestamps. Unique on `(project_id, installation_id, repo_id)`.

This is the table the evaluation pipeline reads to know which repos to clone for a given ticket.

### `jobs` — the queue
Columns: `id`, `kind` (`EVALUATION|EXECUTION|DECOMPOSITION|CODE_REVIEW`), `status` (`QUEUED|RUNNING|SUCCEEDED|FAILED|CANCELLED`), `payload` (jsonb), `idempotency_key` (nullable), `lock_key` (nullable), `attempt`, `max_attempts` (default 3), `priority` (default 0), `note`, `created_at`, `started_at`, `completed_at`, `updated_at`.

Indexes worth knowing about:
- `idx_jobs_idempotency_active` — unique on `idempotency_key WHERE status IN ('QUEUED','RUNNING')`. Enforces "no duplicate non-terminal jobs with the same key".
- `idx_jobs_dequeue` — on `(priority DESC, created_at ASC) WHERE status = 'QUEUED'`. Makes `Claim` cheap.
- `idx_jobs_running_lock_key` — unique on `lock_key WHERE status = 'RUNNING' AND lock_key IS NOT NULL`. Enforces mutual exclusion.
- `idx_jobs_payload_tickets` — GIN on `(payload -> 'tickets')`. Powers `ListByTicketID`.

Mechanics in [flows/job-queue.md](./flows/job-queue.md).

## Migration file ↔ table map

| Migration | Creates |
|---|---|
| `20260208093012_create_accounts_table.sql` | `accounts` |
| `20260208094530_create_organizations_table.sql` | `organizations` |
| `20260208101215_create_account_organizations_table.sql` | `account_organizations` |
| `20260215143022_create_projects_table.sql` | `projects` |
| `20260216112040_create_agents_table.sql` | `agents` |
| `20260301091555_create_ticket_trackers_table.sql` | `ticket_trackers` |
| `20260301103022_create_tickets_table.sql` | `tickets` |
| `20260302151205_create_ticket_labels_table.sql` | `ticket_labels` |
| `20260302154130_create_ticket_relations_table.sql` | `ticket_relations` |
| `20260308113045_create_ticket_threads_table.sql` | `ticket_threads` |
| `20260308115912_create_ticket_thread_messages_table.sql` | `ticket_thread_messages` |
| `20260315164450_create_directives_table.sql` | `directives` |
| `20260329101133_create_vcs_installations_table.sql` | `vcs_installations` |
| `20260403145008_create_vcs_user_identities_table.sql` | `vcs_user_identities` |
| `20260410172255_create_vcs_repository_links_table.sql` | `vcs_repository_links` |
| `20260418093344_create_jobs_table.sql` | `jobs` |
| `20260424134506_create_ticket_evaluations_table.sql` | `ticket_evaluations` |

## Row-level security

All tables have RLS enabled with a deny-all default. Policies are not yet authored — access is mediated entirely at the application layer via the `orgMw` middleware today. When RLS policies are added they will be driven by the authenticated account's org membership.
