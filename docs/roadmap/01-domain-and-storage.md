# Phase 1: Domain & Storage

Foundation layer — define the internal issue model and persist it in SQLite.

## Goal

A self-contained issue store per project. No external dependencies, no sync logic yet. Just CRUD at the storage level.

## Issue entity (internal)

Extends the existing `domain/issue` with fields specific to the internal tracker:

| Field | Type | Notes |
|-------|------|-------|
| `id` | string (ULID) | Internal primary key |
| `project_id` | string | FK → project |
| `title` | string | Required |
| `description` | string | Markdown body |
| `status` | enum | `backlog`, `todo`, `in_progress`, `done`, `cancelled` |
| `priority` | enum | `urgent`, `high`, `medium`, `low` |
| `labels` | []string | Free-form tags |
| `due_date` | *time | Optional deadline |
| `assignee` | string | Agent ID or human identifier |
| `created_at` | time | Immutable |
| `updated_at` | time | Auto-managed |
| `source` | string | Origin: `manual`, `notion`, `linear`, `github` |
| `external_id` | string | ID in the remote tracker (nullable) |
| `external_url` | string | Link back to remote (nullable) |
| `synced_at` | *time | Last sync timestamp (nullable) |

### Status transitions

```
backlog → todo → in_progress → done
                             → cancelled
         todo → cancelled
backlog → cancelled
```

No backward transitions. A cancelled or done issue stays final (new issue if re-opened remotely).

## SQLite schema

```sql
CREATE TABLE issues (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'backlog',
    priority    TEXT NOT NULL DEFAULT 'medium',
    labels      TEXT NOT NULL DEFAULT '[]',   -- JSON array
    due_date    TEXT,                          -- RFC 3339
    assignee    TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,                 -- RFC 3339
    updated_at  TEXT NOT NULL,                 -- RFC 3339
    source      TEXT NOT NULL DEFAULT 'manual',
    external_id TEXT,
    external_url TEXT,
    synced_at   TEXT
);

CREATE INDEX idx_issues_project_status ON issues(project_id, status);
CREATE INDEX idx_issues_project_priority ON issues(project_id, priority);
CREATE UNIQUE INDEX idx_issues_external ON issues(project_id, source, external_id)
    WHERE external_id IS NOT NULL;
```

## Repository port

```go
type InternalIssueRepository interface {
    Create(ctx context.Context, issue Issue) error
    Get(ctx context.Context, id string) (Issue, error)
    Update(ctx context.Context, issue Issue) error
    Delete(ctx context.Context, id string) error
    ListByProject(ctx context.Context, projectID string, filter IssueFilter) ([]Issue, error)
    GetByExternalID(ctx context.Context, projectID, source, externalID string) (Issue, error)
    CountByStatus(ctx context.Context, projectID string) (map[Status]int, error)
}
```

## Adapter

`src/adapters/issuetracker/internal/sqlite/` — implements `InternalIssueRepository` using the existing SQLite infrastructure.

## Tasks

- [ ] Define `InternalIssue` value object in `domain/issue/` (or extend existing `Issue`)
- [ ] Define `InternalIssueRepository` port in `ports/`
- [ ] Define `IssueFilter` struct (status, priority, assignee, label, date range)
- [ ] Implement SQLite adapter with migrations
- [ ] Auto-create internal tracker table when a project is created
- [ ] Unit tests for repository adapter
