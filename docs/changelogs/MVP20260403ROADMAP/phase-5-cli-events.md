# Phase 5 — CLI polish + events

**Goal**: Full CLI command set, event notifications for real-time updates.

**Depends on**: Phase 3 (end-to-end flow working)

---

## 1. CLI commands

### Auth

```
naoki login                    — interactive email + password prompt
naoki logout                   — clear local session
naoki whoami                   — show current user
```

### Project setup

```
naoki projects                 — list projects from service
naoki setup <project>          — clone repos locally, persist mapping
naoki setup --status           — show which projects are set up locally
```

### Issue browsing

```
naoki issues <project>         — list synced issues
naoki issues <project> --status=todo   — filter by status
```

### Job execution

```
naoki resolve <issue-id>       — start + claim + run engine
naoki resolve <issue-id> --project <name>   — explicit project
naoki status                   — show active local jobs
naoki status <job-id>          — show specific job details
naoki cancel <job-id>          — cancel a running job
```

### Datasource (triggers service-side)

```
naoki sync <project>           — trigger issue sync
naoki discover-schema <project>   — trigger schema discovery
```

---

## 2. CLI output

### During job execution

Real-time output from the engine running locally:
```
[hatsu1102] Starting resolution for issue #42: "Fix login redirect loop"
[phase] exploration
[tool] read_file src/auth/handler.go
[tool] search_files "redirect" --path src/auth/
[llm] analyzing codebase...
[tool] edit_file src/auth/handler.go
[tool] exec make test
[phase] done
[git] pushing branch fix/issue-42-login-redirect...
[job] completed — PR: https://github.com/org/repo/pull/123
```

Since the engine runs locally, the CLI reads directly from the engine — no network needed for progress display.

### Job status

```
$ naoki status
JOB ID     ISSUE   PROJECT    STATUS    STARTED       BRANCH
a1b2c3     #42     myproject  running   5 min ago     fix/issue-42
d4e5f6     #18     myproject  completed 2 hours ago   feat/issue-18
```

---

## 3. Event notifications

### Supabase Realtime

Client subscribes to Supabase Realtime channels for:
- **Issue synced**: new issue appeared after a sync → refresh issue list in CLI/UI
- **Job status changed**: another client completed/failed a job → update local view

### Implementation

`adapters/eventchannel/supabase/consumer.go` — subscribe to Postgres changes on `issues` and `jobs` tables filtered by organization.

Lightweight: just updates local cache / triggers CLI refresh. Does NOT trigger jobs.

### GitHub webhooks (service-side)

Service exposes webhook endpoint for GitHub events:
- `PR merged` → update issue status in tracker, mark worktree for cleanup
- `CI failure` → notify (log/event, no auto-action)
- `Review requested` → notify

No new client work needed — service processes these and updates job/issue state. Client sees changes via Realtime subscription.

---

## Verification

Full workflow:
```bash
naoki login
naoki projects
naoki setup myproject
naoki sync myproject
naoki issues myproject
naoki resolve <issue-id>
# watch engine work in terminal
# PR appears on GitHub
naoki status
```
