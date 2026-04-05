# Phase 2: Core Operations

Use cases that operate on the internal tracker — the application layer.

## Goal

Expose clean use cases that the CLI, API, and sync engine all call. No direct repository access from outside this layer.

## Use cases

### CreateIssue

- Validate required fields (title, project exists)
- Assign ULID, set `created_at`/`updated_at`
- Default status `backlog`, default priority `medium`
- Persist via repository

### GetIssue

- Fetch by internal ID
- Return not-found error cleanly

### UpdateIssue

- Accept partial updates (only changed fields)
- Validate status transitions (no backward moves)
- Bump `updated_at`

### DeleteIssue

- Soft or hard? **Hard delete** — this is an internal store, not an audit log. If the remote tracker is the source of record, the issue can be re-synced.

### ListIssues

- Filter by status, priority, assignee, labels, date range
- Sort by priority (urgency score), due date, or updated_at
- Pagination: cursor-based (ULID ordering)

### TransitionStatus

- Dedicated use case (not just UpdateIssue) to enforce the state machine
- Emits domain event (for future metrics/logging)

### PriorityQueue

- `NextProcessable(projectID)` → returns the highest-priority `todo` issue for the given project
- Scoring: `urgency = priority_weight + due_date_proximity + age_bonus`
- This replaces the current `FetchAssignedIssues` → sort → pick pattern

## Domain events (deferred)

These are defined now but wired later (Phase 6):

| Event | When |
|-------|------|
| `IssueCreated` | After Create |
| `IssueStatusChanged` | After TransitionStatus |
| `IssuePrioritized` | After priority change |
| `IssueSynced` | After sync upsert (Phase 4) |

## Tasks

- [ ] Implement `CreateIssue` use case
- [ ] Implement `GetIssue`, `UpdateIssue`, `DeleteIssue` use cases
- [ ] Implement `ListIssues` with filtering and cursor pagination
- [ ] Implement `TransitionStatus` with state machine validation
- [ ] Implement `NextProcessable` priority queue query
- [ ] Define domain event types (emit later)
- [ ] Tests for each use case (especially status transitions and priority scoring)
