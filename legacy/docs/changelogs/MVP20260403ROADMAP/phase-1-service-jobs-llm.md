# Phase 1 — Service: jobs + LLM proxy

**Goal**: Service can receive job requests and proxy LLM calls. Testable with curl — no client needed.

**Depends on**: nothing (builds on existing service)

---

## 1. Shared module setup

Create `source/shared/go.mod`:
```
module naokiagents/shared
go 1.23
```

Every module that needs shared types adds a `replace` directive. Example for `source/service/adapters/httpapi/platform/go.mod`:
```
require naokiagents/shared v0.0.0
replace naokiagents/shared => ../../../../shared
```

This follows the same pattern already used across the 46+ existing `go.mod` files in `source/`.

### DTOs

**`dto/llm.go`** — LLM proxy request/response
```go
type ChatRequest struct {
    JobID         string    // validated against claim
    ClaimToken    string
    EngineVersion string    // e.g. "hatsu1102" (short form)
    Phase         string    // for system prompt lookup (nullable for single-loop)
    Messages      []Message
    Tools         []Tool
    Options       LLMOptions
}

type ChatResponse struct {
    Message      Message
    Usage        TokenUsage
    FinishReason string // stop | tool_calls | length | error
}
```

**`dto/job.go`** — Job lifecycle payloads
```go
type StartJobRequest struct {
    IssueID   string
    ProjectID string
}

type ClaimJobResponse struct {
    ClaimToken string
    Job        JobSummary
}

type CompleteJobRequest struct {
    ClaimToken string
    BranchName string
    HeadSHA    string
}

type FailJobRequest struct {
    ClaimToken string
    Error      string
}
```

**`errors/codes.go`** — Shared error codes between service and client.

---

## 2. Job domain

Fill `source/service/core/domain/job/`.

### Entities

```go
type Job struct {
    ID                string
    IssueID           string
    ProjectID         string
    Status            Status
    Priority          int
    ClaimedByClientID string
    ClaimToken        string
    ClaimedAt         *time.Time
    LastHeartbeatAt   *time.Time
    Error             string
    CreatedAt         time.Time
    UpdatedAt         time.Time
}

type Status string
const (
    Pending   Status = "pending"
    Claimed   Status = "claimed"
    Running   Status = "running"
    Completed Status = "completed"
    Failed    Status = "failed"
    Stale     Status = "stale"
    Cancelled Status = "cancelled"
)
```

### State machine

```go
func (s Status) CanTransitionTo(target Status) bool
```

```
pending → claimed
claimed → running
running → completed | failed | stale
pending | claimed | running → cancelled
```

### DB migration

Create via `supabase migration new add_job_claim_fields`:

```sql
-- supabase/migrations/2026MMDD000000_add_job_claim_fields.sql
ALTER TABLE jobs ADD COLUMN claimed_by_client_id TEXT;
ALTER TABLE jobs ADD COLUMN claim_token UUID;
ALTER TABLE jobs ADD COLUMN claimed_at TIMESTAMPTZ;
ALTER TABLE jobs ADD COLUMN last_heartbeat_at TIMESTAMPTZ;
```

Apply with `supabase db push` (remote) or automatic on `supabase start` (local dev).

**Note**: The existing `adapters/jobqueue/sqlite/` stub is a leftover from the `src/` layout. Jobs are PostgreSQL — the new adapter goes in `adapters/repositories/jobrepository/postgresql/`, matching the pattern of existing repositories (accountrepository, organizationrepository, projectrepository).

---

## 3. Job ports

### Output port

`core/ports/output/jobrepository.go`
```go
type JobRepository interface {
    Create(ctx, job) (string, error)
    GetByID(ctx, id) (*Job, error)
    List(ctx, projectID, filters) ([]Job, error)
    Claim(ctx, jobID, clientID) (claimToken string, err error)
    Heartbeat(ctx, jobID, claimToken) error
    UpdateStatus(ctx, jobID, claimToken, status, fields) error
    MarkStaleJobs(ctx, heartbeatTimeout time.Duration) (int, error)
}
```

### Input ports (use cases)

One per operation: StartJob, ClaimJob, HeartbeatJob, CompleteJob, FailJob, CancelJob, ListJobs, GetJob.

---

## 4. Job repository

`adapters/repositories/jobrepository/postgresql/`

Key queries:
- **Claim**: `UPDATE jobs SET status='claimed', claim_token=gen_random_uuid(), claimed_by_client_id=$1, claimed_at=now() WHERE id=$2 AND status='pending' RETURNING claim_token`
- **Heartbeat**: `UPDATE jobs SET last_heartbeat_at=now() WHERE id=$1 AND claim_token=$2 AND status IN ('claimed','running')`
- **Mark stale**: `UPDATE jobs SET status='stale' WHERE status='running' AND last_heartbeat_at < now() - $1::interval`

---

## 5. Job use cases

`core/application/usecases/jobs/`

| Use case | Input | Logic | Output |
|----------|-------|-------|--------|
| `start/` | issue_id, project_id | validate issue exists, create job (pending) | job_id |
| `claim/` | job_id, client_id | generate claim_token, set claimed | claim_token + job details |
| `heartbeat/` | job_id, claim_token | validate token, update timestamp, set running if claimed | ok |
| `complete/` | job_id, claim_token, branch, SHA | validate token, transition to completed | ok (triggers PR creation later) |
| `fail/` | job_id, claim_token, error | validate token, transition to failed | ok |
| `cancel/` | job_id | transition to cancelled | ok |
| `list/` | project_id, filters | query jobs | []job |
| `get/` | job_id | get job by id | job |

---

## 6. Job HTTP handlers

Wire into `adapters/httpapi/platform/`. Add to routes under protected group.

```
POST /v1/jobs/start            → handlers/jobs/start.go
POST /v1/jobs/{id}/claim       → handlers/jobs/claim.go
POST /v1/jobs/{id}/heartbeat   → handlers/jobs/heartbeat.go
POST /v1/jobs/{id}/complete    → handlers/jobs/complete.go
POST /v1/jobs/{id}/fail        → handlers/jobs/fail.go
POST /v1/jobs/{id}/cancel      → handlers/jobs/cancel.go
GET  /v1/jobs                  → handlers/jobs/list.go
GET  /v1/jobs/{id}             → handlers/jobs/get.go
```

---

## 7. LLM proxy

### Port

`core/ports/output/llmclient.go` — migrate interface from `src/core/ports/llm_client.go`:
```go
type LLMClient interface {
    SendMessage(ctx, messages []Message, tools []Tool, opts Options) (Response, error)
    ModelLimits(model string) ModelLimits
}
```

### DeepSeek adapter

Migrate `src/adapters/llmclient/deepseek/` → `source/service/adapters/llmclient/deepseek/`.

Key pieces: HTTP client, retry with backoff, cost calculation, reasoning model support.

### System prompt storage

Service-side. Keyed by `(engine_version, phase)`. Can start as a simple Go map or config file — doesn't need a DB table yet.

### Use case

`core/application/usecases/llm/chat/`

1. Validate `claim_token` against job
2. Look up system prompt for `engine_version` + `phase`
3. Prepend system prompt to messages
4. Call LLM client
5. Return response

### Handler

```
POST /v1/llm/chat → handlers/llm/chat.go
```

---

## 8. Bootstrap updates

Wire into `presentation/service/internal/bootstrap/bootstrap.go`:
- JobRepository
- All job use cases
- LLM client (DeepSeek)
- LLM chat use case
- New handlers + routes

---

## Verification

Testable without a client:
```bash
# Start a job
curl -X POST localhost:8080/v1/jobs/start -d '{"issue_id":"...","project_id":"..."}'

# Claim it
curl -X POST localhost:8080/v1/jobs/{id}/claim -d '{"client_id":"test-1"}'

# Send a heartbeat
curl -X POST localhost:8080/v1/jobs/{id}/heartbeat -d '{"claim_token":"..."}'

# Proxy an LLM call
curl -X POST localhost:8080/v1/llm/chat -d '{"job_id":"...","claim_token":"...","engine_version":"hatsu1102","messages":[...]}'

# Complete
curl -X POST localhost:8080/v1/jobs/{id}/complete -d '{"claim_token":"...","branch_name":"...","head_sha":"..."}'
```
