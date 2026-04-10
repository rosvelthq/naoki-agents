# Phase 2 — Client core

**Goal**: Client can authenticate, claim a job, run hatsu1102, and execute tools locally.

**Depends on**: Phase 1 (service job endpoints + LLM proxy)

---

## 1. Client domain

Fill stubs in `source/client/core/domain/`.

**`tool/`** — migrate from `src/core/domain/tool/`
```go
type Tool struct {
    Name        string
    Description string
    Parameters  ParameterSchema // wraps json.RawMessage
    ReadOnly    bool
}
```

**`workspace/`**
```go
type Worktree struct {
    Path       string
    BranchName string
    BaseBranch string
}
```

**`job/`** — local representation (subset of service Job)
```go
type Job struct {
    ID         string
    IssueID    string
    ProjectID  string
    ClaimToken string
    Status     string
}
```

---

## 2. Client ports

Fill stubs in `source/client/core/ports/`.

### Output ports

**`output/apiservice.go`** — HTTP interface to service
```go
type APIService interface {
    Login(ctx, email, password) (*Session, error)
    RefreshToken(ctx, refreshToken) (*Session, error)
    StartJob(ctx, issueID, projectID) (jobID string, err error)
    ClaimJob(ctx, jobID) (claimToken string, err error)
    Heartbeat(ctx, jobID, claimToken) error
    LLMChat(ctx, req ChatRequest) (*ChatResponse, error)
    CompleteJob(ctx, jobID, claimToken, branch, sha) error
    FailJob(ctx, jobID, claimToken, errMsg) error
    GetProject(ctx, name) (*Project, error)
    ListIssues(ctx, projectID) ([]Issue, error)
}
```

**`output/toolprovider.go`** — migrate from `src/core/ports/tool_provider.go`
```go
type ToolProvider interface {
    Execute(ctx, toolName string, args json.RawMessage) ToolResult
    ListTools() []tool.Tool
}
```

**`output/workspace.go`**
```go
type WorkspaceManager interface {
    CreateWorktree(issueID, branchName, baseBranch string) (path string, err error)
    CleanupWorktree(path string) error
}
```

---

## 3. API service adapter

`adapters/apiservice/platform/client.go`

HTTP client that implements the APIService port. Key behavior:
- Base URL from config
- Bearer token injected on every request
- Auto-refresh on 401 (transparent to callers)
- Uses shared DTOs for request/response serialization

---

## 4. Tool providers

Migrate from `src/adapters/toolprovider/platform/`.

### Filesystem tools — `core/application/services/tools/platform/fs/`

| Tool | Source | Notes |
|------|--------|-------|
| `read_file` | `src/.../fs/read.go` | Line-by-line output |
| `write_file` | `src/.../fs/write.go` | Full file write |
| `edit_file` | `src/.../fs/edit.go` | Patch/diff apply |
| `list_dir` | `src/.../fs/list.go` | Dir listing with metadata |
| `search_files` | `src/.../fs/search.go` | Grep-like content search |
| `find_files` | `src/.../fs/find.go` | Glob pattern match |

### Git tools — `core/application/services/tools/platform/git/`

| Tool | Source |
|------|--------|
| `git_status` | `src/.../git/status.go` |
| `git_diff` | `src/.../git/diff.go` |
| `git_commit` | `src/.../git/commit.go` |
| `git_log` | `src/.../git/log.go` |
| `git_checkout` | `src/.../git/checkout.go` |
| `git_branch` | `src/.../git/branch.go` |

### Shell — `core/application/services/tools/platform/shell/`

| Tool | Source |
|------|--------|
| `exec` | `src/.../shell/exec.go` |

### Composite — `core/application/services/tools/composite/`

Aggregates multiple providers. Routes tool calls to the owning sub-provider.

Migrate from `src/adapters/toolprovider/composite/`.

---

## 5. Context manager

Migrate from `src/adapters/contextmanager/`.

`core/application/services/context/manager.go`:
- `AddMessage(msg)` — append to context
- `ShouldCompact()` — check if token budget exceeded
- `Compact(ctx)` — summarize old messages, trim context
- `TokensUsed()` — current token count
- `Messages()` — current message list for LLM call

`core/application/services/context/estimator.go`:
- Word-based token estimation (from src)

---

## 6. Engine — hatsu1102

Migrate from `src/adapters/resolutionengine/hatsu2/` into existing stub at `source/client/core/application/services/engine/hatsu1102/`.

Go module: `naokiagents/client/core/application/engine/hatsu1102` (already exists).

### What changes

The engine currently calls `ports.LLMClient.SendMessage()` directly. In the new architecture it must go through the service proxy:

```go
// Before (direct LLM)
response, err := llmClient.SendMessage(ctx, messages, tools, opts)

// After (via service proxy)
response, err := apiService.LLMChat(ctx, ChatRequest{
    JobID:         job.ID,
    ClaimToken:    job.ClaimToken,
    EngineVersion: "hatsu1102",
    Messages:      messages,
    Tools:         tools,
    Options:       opts,
})
```

### What stays the same

- Agent loop: send messages → get response → execute tool calls → repeat
- Tool execution: local, through ToolProvider
- Context management: local, through ContextManager
- Stall detection
- Iteration limits
- Virtual tools: `done`, `return_to_author`

---

## 7. Workspace adapter

Migrate from `src/adapters/workspace/git/` → `adapters/workspace/git/`.

- `CreateWorktree(issueID, branchName, baseBranch)` — `git worktree add`
- `CleanupWorktree(path)` — `git worktree remove`
- Branch naming from project conventions

---

## 8. Local SQLite

Infrastructure: `adapters/infrastructure/sqlite/` or similar.

### Tables

**`setup`**
```sql
CREATE TABLE setup (
    project_id    TEXT NOT NULL,
    project_name  TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    local_path    TEXT NOT NULL,
    remote        TEXT NOT NULL,
    setup_at      TEXT NOT NULL,
    verified_at   TEXT,
    PRIMARY KEY (project_id, repository_id)
);
```

**`local_jobs`**
```sql
CREATE TABLE local_jobs (
    job_id        TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL,
    issue_id      TEXT NOT NULL,
    status        TEXT NOT NULL,
    claim_token   TEXT,
    worktree_path TEXT,
    branch_name   TEXT,
    started_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    last_error    TEXT
);
```

**`client_sessions`**
```sql
CREATE TABLE client_sessions (
    user_id       TEXT PRIMARY KEY,
    access_token  TEXT NOT NULL,
    refresh_token TEXT NOT NULL,
    expires_at    TEXT NOT NULL
);
```

---

## 9. Bootstrap + entry point

`presentation/naoki/bootstrap.go`:
- Open local SQLite
- Create API service adapter (HTTP client with base URL)
- Create tool providers (fs, git, shell → composite)
- Create workspace adapter
- Create context manager factory
- Create engine (hatsu1102)
- Wire use cases

`presentation/naoki/main.go`:
- Load config
- Bootstrap dependencies
- Start CLI / daemon

---

## Verification

With Phase 1 service running:
```bash
# Authenticate
naoki login

# Claim and run a job manually (hardcoded issue for testing)
# Engine should: call LLM via proxy, execute tools locally, complete job
```
