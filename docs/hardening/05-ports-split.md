# Step 5: Organize ports into input/output

## Goal

Split the flat `src/core/ports/` directory into `input/` and `output/`
sub-directories to clarify the direction of each interface.

## Why

The reference codebase separates ports by direction:

- **Output ports** — interfaces the core *calls out to* (repositories,
  external services). Implemented by adapters.
- **Input ports** — interfaces that *drive the core* (event handlers,
  message consumers). Implemented by the core, called by adapters.

Currently all 14 port files sit in a single `ports/` package. As the
system grows (webhooks, event channels, CLI commands), the flat structure
becomes unclear about who implements what.

## Target layout

```
src/core/ports/
├── output/
│   ├── project_registry.go    # ProjectRegistry
│   ├── schema_store.go        # SchemaStore
│   ├── issue_store.go         # IssueStore
│   ├── issue_tracker.go       # IssueTracker
│   ├── job_queue.go           # JobQueue
│   ├── llm_client.go          # LLMClient
│   ├── workspace_manager.go   # WorkspaceManager
│   ├── tool_provider.go       # ToolProvider
│   ├── resolution_engine.go   # ResolutionEngine
│   ├── context_manager.go     # ContextManager
│   ├── auth.go                # AuthProvider
│   ├── command_runner.go      # CommandRunner
│   └── logger.go              # Logger
├── input/
│   └── (empty for now — placeholder for event-driven interfaces)
└── types.go                   # shared types: LLMMessage, LLMResponse, TokenUsage, etc.
```

## What changes

### 1. Create sub-packages

```bash
mkdir -p src/core/ports/output
mkdir -p src/core/ports/input
```

### 2. Move files

Move every existing port file except `types.go` into `output/`.

`types.go` stays at the `ports` package level since both input and output
ports reference these shared types.

### 3. Update package declarations

Each moved file changes its package from `ports` to `output`:

```diff
- package ports
+ package output
```

### 4. Update all imports

Every file that references a port interface needs its import updated:

```diff
- "naoki/core/ports"
+ "naoki/core/ports/output"
```

This is a mechanical change — use `sed` or IDE refactoring.

Common import sites:
- All usecase files (`src/core/application/usecases/...`)
- All adapter files (`src/adapters/...`)
- Both presentation layers (`src/presentation/...`)
- Worker files (`src/core/application/workers/...`)

### 5. Shared types import

Files that only need `LLMMessage`, `LLMResponse`, etc. still import
`"naoki/core/ports"`. Files that need interfaces import
`"naoki/core/ports/output"`. Some files will need both.

### 6. Future input ports

When event-driven patterns are added (e.g., issue webhooks, job
completion events), their interfaces go in `input/`:

```go
// input/issue_events.go
package input

type IssueEventHandler interface {
    OnIssueCreated(ctx context.Context, issue issue.Issue) error
    OnIssueUpdated(ctx context.Context, issue issue.Issue) error
}
```

These would be **implemented by the core** (usecases) and **called by
adapters** (webhook receiver, event channel consumer).

## Risk

This step has the largest blast radius (every file that imports `ports`).
Do it last, in a single commit, to keep the diff reviewable.

Use `go build ./...` from the workspace root to catch all broken imports.

## How to verify

- `go build ./...` passes from workspace root.
- `go vet ./...` passes.
- No file imports the old `"naoki/core/ports"` for an interface that moved to `output/`.
- `types.go` remains accessible at the `ports` package level.
