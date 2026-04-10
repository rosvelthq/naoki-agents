# Multi-Repository Routing & Cross-Repo Support

## Status: In Progress

## Problem

A single issue tracker (e.g., one Notion database) can contain tickets targeting different repositories within the same project. Currently the system routes all issues to `Repositories[0]`, so two tickets — one for frontend, one for backend — both land on the same repo.

Additionally, some tickets span multiple repositories (e.g., "add endpoint + wire it in the UI"), requiring either repo-switching within one job or decomposition into sub-tasks.

## What We've Built (this branch)

### A. Repo-keyed workspace map
- `wire.go` now creates one `WorkspaceManager` per repository (keyed by `repo.ID`), not per project.
- A `projectRepos` map (`projectID → []Repository`) gives the use case access to all repos in a project.

### B. MultiRepoToolProvider (`src/adapters/toolprovider/multirepo/`)
- Wraps N per-repo `ToolProvider` instances behind a single `ports.ToolProvider`.
- Exposes two virtual tools the agent can call:
  - `list_repositories` — shows available repos and which is active.
  - `switch_repository` — swaps the active root; all subsequent fs/git tools target the new repo.
- Thread-safe (mutex-guarded active pointer).

### C. LLM-based repository selection
- Before creating worktrees, `selectRepositories()` calls the LLM with the issue title/description and the list of available repos.
- The LLM returns:
  - `repository_ids` — which repo(s) to target.
  - `strategy` — `"switch"` (agent works across repos in one job) or `"split"` (decompose into independent sub-tasks).
- Single-repo projects skip the LLM call entirely.
- Selection is cached on `Job.RepositoryIDs` so restarts don't re-query.

### D. Sub-task splitting (partial)
- `Job` now has `ParentJobID` and `RepositoryIDs` fields (persisted via migration v5).
- `NewSubJob()` constructor creates a child job bound to one repo.
- `executeWithSubJobs()` creates one child job per repo and completes the parent.
- `coordinateSubJobs()` checks child status and aggregates.
- `ListSubJobs()` added to `JobQueue` port and SQLite adapter.

### What's missing from sub-task splitting
Sub-jobs are internal only — they share the parent's `IssueID`. The external issue tracker has no visibility into the decomposition beyond a comment. This is the gap described below.

---

## What's Missing: Full Write Support

The infrastructure currently supports **reading** from external trackers and **limited writes** (status, labels, comments). To fully support multi-repo workflows, the system needs to **create and update issues programmatically**.

### Current write capabilities

| Operation | IssueTracker port | Notion adapter | Notion infra client |
|-----------|-------------------|----------------|---------------------|
| Update status | `UpdateStatus()` | `UpdatePage()` with Status/Select | `UpdatePage()` |
| Add comment | `AddComment()` | `CreateComment()` | `CreateComment()` |
| Set/add/remove labels | `SetLabels()` etc. | `UpdatePage()` with MultiSelect | `UpdatePage()` |
| Request clarification | `RequestClarification()` | comment + label | composed |
| **Create issue** | **missing** | **missing** | **missing** (`CreatePage` not implemented) |
| **Update title** | **missing** | **missing** | infra supports via `UpdatePage` but port doesn't expose |
| **Update description** | **missing** | **missing** | complex (blocks vs property) |
| **Update assignee** | **missing** | **missing** | infra supports via `UpdatePage` but port doesn't expose |
| **Update priority** | **missing** | **missing** | same |
| **Link issues** | **missing** | **missing** | Notion relations or comments |

### Why this matters

1. **Sub-task visibility**: When a cross-repo ticket is decomposed, each sub-task should appear as a child item in the tracker so the team can track per-repo progress.
2. **PR linking**: After creating a PR, the system should update the issue with the PR URL (currently done via comment, but a dedicated property would be better).
3. **Agent-initiated work**: The agent may discover additional work during implementation. It should be able to create follow-up tickets rather than just commenting.

---

## Implementation Plan

### Phase 1: Issue creation infrastructure

**Goal**: The system can create new issues in the external tracker.

#### Step 1.1: Add `CreatePage` to Notion infra client

**File**: `src/infrastructure/notion/client.go`

```go
func (c *Client) CreatePage(ctx context.Context, req CreatePageRequest) (*Page, error)
```

Maps to Notion API: `POST /v1/pages`

**File**: `src/infrastructure/notion/types.go` — add:

```go
type CreatePageRequest struct {
    Parent     Parent              `json:"parent"`
    Properties map[string]Property `json:"properties"`
    Children   []Block             `json:"children,omitempty"` // optional body blocks
}

type Parent struct {
    DatabaseID string `json:"database_id,omitempty"`
    PageID     string `json:"page_id,omitempty"`
}
```

#### Step 1.2: Add `CreateIssue` to IssueTracker port

**File**: `src/core/ports/issue_tracker.go`

```go
type CreateIssueRequest struct {
    Title       string
    Description string
    Status      issue.Status
    Priority    issue.Priority
    Assignee    string
    Labels      []string
    ParentID    string // external ID of parent issue (for linking)
}

type IssueTracker interface {
    // ... existing methods ...
    CreateIssue(ctx context.Context, req CreateIssueRequest) (externalID string, err error)
}
```

#### Step 1.3: Implement in Notion adapter

**File**: `src/adapters/issuetracker/notion/tracker.go`

```go
func (t *Tracker) CreateIssue(ctx context.Context, req ports.CreateIssueRequest) (string, error) {
    // Build Notion properties from the config's field mappings (reverse of mapper.go)
    // Call client.CreatePage() with parent = {database_id: t.cfg.DatabaseID}
    // Return the new page ID
}
```

This requires a **reverse mapper** — converting domain fields back to Notion properties using the tracker config. The field mapping config already stores `ExternalFieldKey` and `ExternalFieldType` for each internal field, so the reverse path is derivable.

#### Step 1.4: Update mock implementations

Add `CreateIssue` stub returning `"", nil` to all mock IssueTracker implementations in test files.

---

### Phase 2: Sub-task creation in tracker

**Goal**: When `executeWithSubJobs()` decomposes a ticket, it creates child items in the tracker.

#### Step 2.1: Create child issues per repo

In `executeWithSubJobs()`, after creating child jobs:

```go
for _, repo := range repos {
    childTitle := fmt.Sprintf("[%s] %s", repoLabel(repo), iss.Title)
    externalID, err := tracker.CreateIssue(ctx, ports.CreateIssueRequest{
        Title:       childTitle,
        Description: iss.Description,
        Status:      issue.StatusTodo,
        Priority:    iss.Priority,
        Assignee:    iss.Assignee,
        Labels:      append(iss.Labels, "auto-decomposed"),
        ParentID:    iss.ExternalID,
    })
    // Store externalID on the sub-job so it tracks against the child issue
}
```

#### Step 2.2: Add `ExternalIssueID` to Job

The child job needs to reference the newly created tracker item (not the parent issue). This lets the agent update status, add comments, and create PRs against the correct tracker item.

```go
// In job.go
ExternalIssueID string // tracker item this job resolves (may differ from IssueID for sub-jobs)
```

#### Step 2.3: Link parent and child issues

After creating child issues, comment on the parent with links:

```
Decomposed into repository-specific sub-tasks:
- [frontend] Build Task Management UI → <notion-url>
- [backend] Implement Task CRUD API → <notion-url>
```

---

### Phase 3: General property updates

**Goal**: The system can update any issue property, not just status and labels.

#### Step 3.1: Add `UpdateIssue` to port

```go
type UpdateIssueRequest struct {
    Title       *string          // nil = don't change
    Description *string
    Status      *issue.Status
    Priority    *issue.Priority
    Assignee    *string
    Labels      *[]string
    DueDate     *time.Time
}

type IssueTracker interface {
    // ... existing ...
    UpdateIssue(ctx context.Context, externalID string, req UpdateIssueRequest) error
}
```

This replaces the individual `UpdateStatus()` / `SetLabels()` methods with a unified update (those can remain as convenience wrappers).

#### Step 3.2: Implement in Notion adapter

Build a Notion `UpdatePageRequest` from non-nil fields using the reverse mapper. Single `client.UpdatePage()` call.

#### Step 3.3: Agent tool for issue updates (future)

Expose `update_issue` as a tool the agent can call during execution — e.g., to add notes, update status as it progresses, or create follow-up tickets.

---

### Phase 4: Issue linking and relations (future)

- Notion supports "Relation" properties — bidirectional links between database items.
- If the project's database has a relation property (e.g., "Parent task" / "Sub-tasks"), the system could use it instead of/in addition to comments.
- This requires schema discovery to detect relation properties and their target databases.

---

## File Impact Summary

| File | Phase | Change |
|------|-------|--------|
| `src/infrastructure/notion/client.go` | 1 | Add `CreatePage()` |
| `src/infrastructure/notion/types.go` | 1 | Add `CreatePageRequest`, `Parent` types |
| `src/core/ports/issue_tracker.go` | 1 | Add `CreateIssue()`, `CreateIssueRequest` |
| `src/adapters/issuetracker/notion/tracker.go` | 1 | Implement `CreateIssue()` |
| `src/adapters/issuetracker/notion/reverse_mapper.go` | 1 | New: domain→Notion property conversion |
| Test mocks (5+ files) | 1 | Add `CreateIssue` stub |
| `src/core/application/usecases/process_issue.go` | 2 | Create child issues in `executeWithSubJobs()` |
| `src/core/domain/job/job.go` | 2 | Add `ExternalIssueID` field |
| `src/adapters/jobqueue/sqlite/` | 2 | Persist `ExternalIssueID` |
| `src/infrastructure/sqlite/migrations.go` | 2 | Migration v6 |
| `src/core/ports/issue_tracker.go` | 3 | Add `UpdateIssue()`, `UpdateIssueRequest` |
| `src/adapters/issuetracker/notion/tracker.go` | 3 | Implement `UpdateIssue()` |

## Dependencies

- Phase 1 is self-contained.
- Phase 2 depends on Phase 1.
- Phase 3 is independent of Phase 2 (can be done in parallel).
- Phase 4 depends on schema discovery (already partially built).

## Testing Strategy

- **Unit**: Mock `CreatePage` in Notion client; verify `CreateIssue` builds correct properties.
- **Integration**: Use Notion API sandbox to create real pages; verify they appear in database.
- **E2E**: Create a multi-repo issue, run naoki, verify child items appear in Notion with correct titles/labels.
