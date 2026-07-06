# service-jobsgen

Auto-detects the queue rows that the live business logic would have written
but currently does not exist, and enqueues them. Use it after a
`supabase db reset` + `service-seed`, or any time you suspect the queue is
missing the jobs the workers should be picking up.

## What it generates

| Kind | Detection rule | Idempotency / lock keys |
| --- | --- | --- |
| `NAOKIFILE_EVALUATION` | every `vcs_repository_links.repository_id` that has no `succeeded` `repo_image_builds` row and no `QUEUED`/`RUNNING` job already in flight | `idempotency_key = repo:<repo>:naokifile-evaluation`, `lock_key = repo:<repo>` |
| `EVALUATION` | every `tickets` row with `status='TO_DO'`, an ACTIVE org agent assignment (`tkt_ticket_agents`), whose tracker→project has ≥ 1 link, and no `QUEUED`/`RUNNING` evaluation job already in flight | `idempotency_key = ticket:<id>:tickets_evaluation`, `lock_key = project:<id>` |

Both shapes match the live use cases byte-for-byte:

- `source/service/core/application/usecases/repos/enqueue_evaluation`
- `source/service/core/application/services/ticketmove/enqueue_eval.go`

## Usage

```bash
# Detect + enqueue both kinds
go run -C scripts/service/jobsgen .

# Just preview the plan
go run -C scripts/service/jobsgen . -dry-run

# Only one kind
go run -C scripts/service/jobsgen . -only naokifile
go run -C scripts/service/jobsgen . -only evaluation

# Force re-enqueue NAOKIFILE_EVALUATION even when a succeeded build exists
go run -C scripts/service/jobsgen . -only naokifile -include-built
```

`INTERNAL__DATABASE_URLS__PRIMARY` is required. Env loading mirrors `service-seed`: presentation
`.env` via `scripts/service/dotenv`, merged over the current shell.

## Idempotency

Re-running is safe. Every insert uses

```sql
ON CONFLICT (idempotency_key)
  WHERE idempotency_key IS NOT NULL AND status IN ('QUEUED','RUNNING')
  DO NOTHING
```

which pairs with the partial unique index `idx_jobs_idempotency_active` from
`supabase/migrations/20260418093344_create_jobs_table.sql`. The detection
queries pre-filter on the same predicate so the printed plan matches what is
actually inserted.
