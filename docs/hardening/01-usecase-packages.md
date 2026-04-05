# Step 1: Usecase packages

## Goal

Restructure `src/core/application/usecases/` so each operation lives in its
own package with a consistent three-file contract:

```
usecases/projects/create/
├── command.go      # input DTO
├── response.go     # output DTO
└── use_case.go     # Execute(ctx, Command) (Response, error)
```

## Why

- Flat files mix multiple concerns (process_issue.go is 500+ lines).
- No clear input/output boundary — handlers build ad-hoc structs.
- Hard to test a single operation in isolation.

## What changes

### 1. Project CRUD usecases

Create these packages under `usecases/projects/`:

**`create/`**

```go
// command.go
type Command struct {
    AccountID    string
    Name         string
    BaseBranch   string
    Repositories []RepositoryRef
    IssTrackers  []IssTrackerRef
    Directives   []DirectiveRef
}

type RepositoryRef struct {
    LocalPath string
    Remote    string
}
type IssTrackerRef struct {
    Adapter     string
    DashboardID string
}
type DirectiveRef struct {
    Kind    string
    Name    string
    Content string
}
```

```go
// response.go
type Response struct {
    Name       string
    BaseBranch string
}
```

```go
// use_case.go
type UseCase struct {
    registry   ports.ProjectRegistry
    schema     ports.SchemaStore
    tracker    ports.IssueTracker
    llm        ports.LLMClient
    logger     ports.Logger
}

func New(registry ports.ProjectRegistry, schema ports.SchemaStore, ...) *UseCase

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
    // 1. Build project domain object
    // 2. Persist via registry
    // 3. Clone repositories (if remote provided)
    // 4. Add issue trackers + discover schemas
    // 5. Upsert directives
    // Return response
}
```

**`get/`** — `Command{Name string}` → `Response{Project}`

**`list/`** — `Command{AccountID string}` → `Response{[]ProjectSummary}`

**`delete/`** — `Command{Name string}` → no response (just error)

**`repositories/add/`** — `Command{ProjectName, Refs}` → `Response{[]Repository}`

**`repositories/list/`** — `Command{ProjectName}` → `Response{[]Repository}`

**`repositories/remove/`** — `Command{ProjectName, Refs}` → no response

Same pattern for `directives/` and `isstrackers/` sub-packages.

### 2. Refactor existing usecases

The existing flat files need to be split:

| Current file | Target package |
|---|---|
| `process_issue.go` | `jobs/process/` (single-repo) and `jobs/processmulti/` (multi-repo) |
| `sync_issues.go` | `issues/sync/` |
| `discover_schema.go` | `issues/discoverschema/` |
| `cancel_job.go` | `jobs/cancel/` |
| `retry_job.go` | `jobs/retry/` |

### 3. Move business logic out of handlers

The current `handlers.go` contains logic that belongs in usecases:

| Logic in handler | Move to |
|---|---|
| `cloneRepository()` | `projects/create/use_case.go` |
| `discoverTrackerSchema()` | `issues/discoverschema/use_case.go` (already exists, just wire it) |
| `parseRepositoryRef()` | `projects/create/command.go` (as a constructor/validator) |
| `parseIsstrackerRef()` | Same pattern |
| `parseDirectiveRef()` | Same pattern |
| `generateID()` | Keep in domain or shared util |

## How to verify

- Every usecase package compiles independently.
- `go vet ./src/core/application/usecases/...` passes.
- Existing integration tests still pass (update imports).
- Each `Execute` method is unit-testable with mocked ports.

## Estimated scope

~15 new packages, each with 3 small files. Most content is extracted from
`handlers.go` and `process_issue.go` — net new code is minimal.
