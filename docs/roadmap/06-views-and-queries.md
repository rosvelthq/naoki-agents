# Phase 6: Views & Queries

Rich querying, filtering, and dashboard-style output for the internal tracker.

## Goal

Make the internal tracker useful beyond just feeding the pipeline. Users and agents can inspect project health, find patterns, and understand workload — all from `naoki` commands.

## Queries

### Board view

```
naoki issue board --project P
```

```
BACKLOG (3)        TODO (2)           IN PROGRESS (1)    DONE (5)
───────────        ────────           ──────────────     ────────
#12 Fix auth       #8  Add search    #15 Refactor API   #1  Init project
#14 Update deps    #11 Write tests                      #3  Add CLI
#16 Typo in docs                                        #6  Fix crash
                                                        #9  Add logging
                                                        #10 Update docs
```

Column layout in terminal, grouped by status, sorted by priority within each column.

### Summary / stats

```
naoki issue stats --project P
```

| Metric | Value |
|--------|-------|
| Total issues | 11 |
| Backlog | 3 |
| Todo | 2 |
| In progress | 1 |
| Done | 5 |
| Avg time to done | 2.3 days |
| Oldest open | #12 (5 days) |

### Search

```
naoki issue list --project P --search "auth" --labels security
```

Full-text search across title and description + label filtering.

### Activity log

```
naoki issue log --project P [--since 2d]
```

Recent status transitions and sync events. Powered by domain events from Phase 2.

## Domain events (wiring)

Wire the deferred events from Phase 2:

- Store events in `issue_events` table
- `IssueCreated`, `IssueStatusChanged`, `IssueSynced`
- Query by project, time range, event type

```sql
CREATE TABLE issue_events (
    id         TEXT PRIMARY KEY,
    issue_id   TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload    TEXT NOT NULL DEFAULT '{}',  -- JSON
    created_at TEXT NOT NULL
);

CREATE INDEX idx_issue_events_project ON issue_events(project_id, created_at);
```

## Tasks

- [ ] Implement board view (terminal column layout)
- [ ] Implement stats query and CLI output
- [ ] Add full-text search (SQLite FTS5 or LIKE fallback)
- [ ] Implement activity log with event storage
- [ ] Wire domain events from use cases to event table
- [ ] Tests for query edge cases (empty project, all-done, no events)
