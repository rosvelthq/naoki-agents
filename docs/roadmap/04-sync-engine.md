# Phase 4: Sync Engine

Bidirectional synchronization between remote issue trackers and the internal store.

## Goal

Remote trackers (Notion, Linear, GitHub Issues) push their issues into the internal tracker. Status updates from agent work flow back to the remote. The internal tracker is always the canonical source for the agent pipeline.

## Sync direction

```
┌─────────────┐         ┌──────────────────┐         ┌──────────┐
│ Remote      │──pull──▶│ Sync Engine      │──write──▶│ Internal │
│ Tracker     │◀──push──│                  │◀──read───│ Tracker  │
└─────────────┘         └──────────────────┘         └──────────┘
```

### Inbound (remote → internal)

1. Fetch assigned issues from remote tracker (existing `FetchAssignedIssues`)
2. For each remote issue:
   - **Match** by `(project_id, source, external_id)`
   - **Create** if no match exists — map remote fields to internal schema
   - **Update** if match exists and remote `updated_at > synced_at`
   - **Skip** if no changes detected
3. Stamp `synced_at` on the internal issue

### Outbound (internal → remote)

1. When agent transitions an internal issue status (e.g. `todo → in_progress → done`)
2. Sync engine calls `UpdateStatus` on the remote tracker
3. When agent adds a comment (PR link, clarification), propagate to remote via `AddComment`

### Conflict resolution

Simple: **remote wins on content, internal wins on status during agent execution**.

- If the remote issue title/description changed while the agent is working → update internal copy, but don't restart the pipeline.
- If a human changes the remote status to `cancelled` while agent is working → detect via `HasChanged`, abort pipeline, mark internal as `cancelled`.

## Sync loop

Extends the existing `SyncWorker`:

```
every sync_interval:
    for each project:
        for each remote tracker in project:
            inbound_sync(tracker, project)

    for each project:
        outbound_sync(project)  // push pending status changes
```

### Deduplication

The unique index `(project_id, source, external_id)` prevents duplicate imports. The `GetByExternalID` query handles upsert logic.

## Field mapping

Reuse the existing `tracker.FieldMapping` and `tracker.ValueMapping` domain entities. The sync engine reads these mappings to translate between remote schemas and the internal schema.

| Internal field | Mapped from |
|----------------|-------------|
| `title` | Notion: page title / Linear: issue title |
| `description` | Notion: page body / Linear: description |
| `status` | Per-tracker status mapping (already in config) |
| `priority` | Per-tracker priority mapping (already in config) |
| `labels` | Notion: multi-select / Linear: labels |
| `due_date` | Notion: date property / Linear: dueDate |
| `assignee` | Match against `agent_assignee_value` in tracker config |

## Tasks

- [ ] Implement `InboundSync` use case (remote → internal upsert)
- [ ] Implement `OutboundSync` use case (internal status → remote)
- [ ] Extend `SyncWorker` to call both sync directions
- [ ] Handle conflict scenarios (remote cancel during execution)
- [ ] Map existing `tracker.FieldMapping` to internal issue fields
- [ ] Add `synced_at` tracking to detect drift
- [ ] Integration tests with mock remote tracker
