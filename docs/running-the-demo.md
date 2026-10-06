# Running the Evaluation Demo End-to-End

This runbook takes the seeded demo org from plan 01, plugs in a real
GitHub repository, and walks the Evaluation flow (plans 02–05) end-to-end:
ticket → TODO → queued job → per-repo container (Docker locally, ECS in
prod) → DeepSeek plan → comment on the ticket.

If anything diverges from these steps, the [plan documents](../.context/plans/)
are the source of truth — this page is optimised for "demo today" not
"every possible configuration".

---

## 1. Prerequisites

- **Docker** reachable on the host (Docker Desktop on macOS / Windows,
  Docker on Linux, or colima with `DOCKER_HOST` set). `docker version`
  must succeed.
- **Supabase stack** running locally (`supabase start`) — the service
  speaks directly to its Postgres at `127.0.0.1:11022`.
- **A GitHub App** you control, installed on the repo you want to
  evaluate. Installation ID + app private key available.
- **A DeepSeek API key** (recommended) — sign up at
  https://platform.deepseek.com/. Without one the service falls back to
  the mock LLM, which still exercises the full pipeline but produces a
  hard-coded placeholder comment.

---

## 2. Environment

Put these in `.env` (or export in your shell). Only the starred items
are required for the demo; the rest have sensible defaults.

```bash
# --- Supabase / DB (required) ---
EXTERNALS__SUPABASE__URL=http://127.0.0.1:11021
EXTERNALS__SUPABASE__PUBLISHABLE_KEY=<copy from `supabase status`>
EXTERNALS__SUPABASE__SECRET_KEY=<copy from `supabase status`>
INTERNAL__DATABASE_URLS__PRIMARY=postgresql://postgres:postgres@127.0.0.1:11022/postgres

# --- GitHub App (required for real-repo demo) ---
EXTERNALS__GITHUB__APP__ID=<numeric id>
EXTERNALS__GITHUB__APP__SLUG=<kebab-slug>
EXTERNALS__GITHUB__PRIVATE_KEY_PATH=/absolute/path/to/private-key.pem
EXTERNALS__GITHUB__WEBHOOK_SECRET=<shared secret>
EXTERNALS__GITHUB__INSTALL_STATE_SECRET=<32-byte random>
EXTERNALS__GITHUB__INSTALL_SUCCESS_REDIRECT_URL=http://localhost:5173/integrations/github/callback

# GitHub OAuth (user-level) — required to link repos from the UI
EXTERNALS__GITHUB__OAUTH__CLIENT_ID=<from your GH App "OAuth" screen>
EXTERNALS__GITHUB__OAUTH__CLIENT_SECRET=<same>
EXTERNALS__GITHUB__OAUTH__REDIRECT_URL=http://localhost:5173/integrations/github/oauth-callback
EXTERNALS__GITHUB__OAUTH__STATE_SECRET=<32-byte random>

# --- Evaluation loop (required) ---
INTERNAL__ENVIRONMENT__PROVIDER=docker
INTERNAL__JOBS__ENABLED=true
INTERNAL__JOBS__AGENTIC__ENABLED=false

# --- LLM (recommended) ---
EXTERNALS__DEEPSEEK__API_KEY=sk-...
PRESENTATION__WORKERS__EVALUATION__MODEL=deepseek-chat
```

If `EXTERNALS__DEEPSEEK__API_KEY` is empty the service logs
`EXTERNALS__DEEPSEEK__API_KEY unset — using mock LLM` on boot and every
evaluation returns `mock: no response queued` as the "plan". This is
acceptable for testing the plumbing; not for a user-facing demo.

---

## 3. Migrations and seed

```bash
# Apply migrations (this ships the jobs table shape, agents table, etc.)
supabase db push

# Seed user1@example.com / UOne / one project / one tracker / one ticket.
# The ticket is created in TODO with assigned_agent_id = Naoki Fullstack.
go run -C scripts/service/seed . demo
```

The seed is idempotent — rerun it to restore the demo state after a
messy run.

---

## 4. Start the service

```bash
go run ./source/service/presentation/service
```

Expected log lines on a healthy start (order may vary):

```
evaluation worker starting worker_id=evaluation-worker
reaper starting interval=1m0s reap_age=10m0s
Service API listening on :8080
```

If you see `evaluation worker disabled: ...` the message lists which
prerequisite is missing (runtime, VCS registry, or workspace root).

---

## 5. Link a real GitHub repository

Open http://localhost:5173, log in as `user1@example.com`, install the
GitHub App on the repo you want, then on the project page pick the repo
from the installation picker. This hits
`POST /v1/projects/{id}/repository-links` and inserts one
`vcs_repository_links` row.

Confirm the link row exists:

```bash
psql "$INTERNAL__DATABASE_URLS__PRIMARY" -c "SELECT project_id, repo_full_name, installation_id FROM vcs_repository_links;"
```

---

## 6. Trigger the evaluation

In the workbench, open the demo ticket. If it's already in `TODO`, move
it to `BACKLOG` and then back to `TODO` — the plan-02 enqueue hook fires
on the transition, not on the current state.

(You can also `curl` directly):

```bash
# Get an access token from OTP verify (/v1/auth/otp + /v1/auth/otp/verify) or workbench session, then:
curl -X POST http://localhost:8080/v1/tickets/<ticketId>/transition \
  -H "Authorization: Bearer $TOKEN" \
  -H "X-Organization-Id: <orgId>" \
  -H "Content-Type: application/json" \
  -d '{"status":"TODO"}'
```

---

## 7. Observe the loop

Three watch windows (in separate terminals) make it obvious:

```bash
# 1. The job row — should go QUEUED → RUNNING → FINISHED in ~30s.
#    GET /v1/jobs was removed; query orc_jobs directly:
watch -n1 'psql "$INTERNAL__DATABASE_URLS__PRIMARY" -t -c "SELECT id, kind, status, attempt FROM orc_jobs WHERE payload::jsonb @> '\''{\"tickets\":[\"<ticketId>\"]}'\''::jsonb ORDER BY created_at DESC LIMIT 3"'

# 2. The container lifecycle.
watch -n1 'docker ps --filter label=naoki.job_id'

# 3. The host workspace — appears then disappears after success.
watch -n1 'ls -la /var/tmp/naoki-workspaces/ 2>/dev/null'
```

When the job hits `SUCCEEDED`, the ticket's SYSTEM thread carries a
comment with:

```
<!-- naoki-evaluation:<jobID> -->
### Naoki Evaluation — <ticket title>

#### owner/repo

**Proposed plan**

<deepseek output>

_Posted by naoki[bot] • job <jobID>_
```

Query `orc_jobs` (or inspect the SYSTEM thread comment below) for the
final row with `status=FINISHED` and a succeeded log entry.

---

## 8. Re-running / idempotency

Running the flow a second time on the same ticket (e.g. toggle
`TODO` → `BACKLOG` → `TODO`) **does not** duplicate the comment: the
marker `<!-- naoki-evaluation:<jobID> -->` is checked before every
post. You get either the same comment (if the old job is still the
latest) or a new comment with a fresh job ID alongside the old one.

To replay with a fresh job ID, delete the old job row first:

```sql
DELETE FROM jobs WHERE payload->'tickets' ? '<ticketId>';
```

---

## 9. Teardown

```bash
# Stop the service: Ctrl-C.
# The worker's `defer` and the reaper clean up containers + workspaces.
# If a previous crash left orphans:
docker ps -aq --filter label=naoki.job_id | xargs -r docker rm -f
rm -rf /var/tmp/naoki-workspaces/*
```

---

## Known simplifications shipped with this demo

Things the plan specs call for that this demo intentionally does NOT do
yet — they are follow-up work, not bugs:

- **No dedicated "naoki[bot]" account row.** Comments are posted with
  `Author = AGENT` and `AccountID = NULL`. Cosmetic; the workbench
  should render these as bot messages.
- **Ticket → project resolution picks the org's first project.**
  Tickets are tracker-scoped and trackers are org-scoped, so the demo
  seed's one-project-per-org layout hides the ambiguity. An organization with
  multiple projects would need a schema change (plan 02.1 / future).
- **EVALUATION verdict + branching is now wired** (plan 04 follow-up).
  Each evaluation writes `complexity` / `confidence` onto the ticket,
  appends a row in `ticket_evaluations`, and enqueues a follow-up
  EXECUTION (or DECOMPOSITION) job — but the workers for those kinds
  are not implemented yet, so those jobs sit in `QUEUED` until a future
  plan adds them. AMBIGUOUS verdicts move the ticket to `BLOCKED` and
  enqueue nothing.
- **Internal tickets only.** GitHub-issue-backed tickets return
  `ErrGitHubNotImplemented` from the publish use case — future work.
- **Mock LLM fallback.** When `EXTERNALS__DEEPSEEK__API_KEY` is missing the
  service still boots and evaluates — useful for CI, not for demo.

---

## Troubleshooting

| Symptom | Likely cause |
|---|---|
| `evaluation worker disabled: INTERNAL__ENVIRONMENT__PROVIDER is not set` | set it to `docker` or `mock`. |
| `evaluation worker disabled: GitHub App credentials are not configured` | `EXTERNALS__GITHUB__APP__ID` or `EXTERNALS__GITHUB__PRIVATE_KEY_PATH` missing. |
| Job stuck in `QUEUED` | No worker claiming — check the startup logs for `evaluation worker starting`. |
| Job goes straight to `FAILED` | Check `last_error` on the jobs row — usual culprits: Docker daemon unreachable, private repo without a valid installation token, DeepSeek key invalid. |
| Comment doesn't appear on the ticket | Ensure the ticket has a `SYSTEM` thread (created lazily on first publish). The raw comment is in `messages` table keyed on that thread. |
| `deepseek: 401 ...` in logs | API key wrong or revoked. Restart the service after fixing the env. |
