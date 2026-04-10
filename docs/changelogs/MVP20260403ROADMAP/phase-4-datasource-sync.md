# Phase 4 — Datasource sync

**Goal**: Service pulls issues from Notion (and eventually other trackers).

**Depends on**: Phase 1 (LLM client needed for schema discovery)

Can run in parallel with Phase 2-3.

---

## 1. Issue tracker port

`source/service/core/ports/output/issuetracker.go`

Migrate interface from `src/core/ports/issue_tracker.go`:
```go
type IssueTracker interface {
    FetchAssignedIssues(ctx) ([]Issue, error)
    GetIssue(ctx, externalID) (*Issue, error)
    UpdateStatus(ctx, externalID, status) error
    AddComment(ctx, externalID, body) error
    GetSchema(ctx) (json.RawMessage, error)
}
```

---

## 2. Notion adapter

Migrate from `src/adapters/issuetracker/notion/` → `source/service/adapters/issuetracker/notion/`.

Depends on `src/infrastructure/notion/` (Notion API client with pagination).

Also migrate: `source/service/infrastructure/notion/`.

### Blocker

Notion public integration hasn't been created yet. The adapter code can be migrated but can't be tested end-to-end until:
- Integration is created in Notion
- Connection is established from user's Notion workspace
- Token is available

No OAuth2 needed — Notion internal integrations use a bearer token that the user configures.

---

## 3. Issue store

`source/service/adapters/issuestore/` — persistence for synced issues.

The `issues` table already exists in the Supabase migration. Need:
- `core/ports/output/issuestore.go` — Upsert, GetByExternalID, ListByTracker
- `adapters/repositories/issuerepository/postgresql/` — SQL implementations

---

## 4. Schema store

`source/service/adapters/schemastore/` — persistence for field/value mappings.

Tables already exist: `isstracker_schemas`, `isstracker_field_mappings`, `isstracker_value_mappings`.

Need:
- `core/ports/output/schemastore.go` — SaveSchema, SaveMappings, GetMappings
- `adapters/repositories/schemarepository/postgresql/` — SQL implementations

---

## 5. Schema discovery use case

Migrate from `src/core/application/usecases/discover_schema.go`.

`core/application/usecases/discoverschema/`

1. Call `issueTracker.GetSchema()` → raw JSON
2. Send to LLM with discovery prompt → get field mappings
3. Persist in schema store

### Endpoint

```
POST /v1/projects/{name}/discover-schema
```

Requires: project has at least one issue tracker configured.

---

## 6. Issue sync use case

Migrate from `src/core/application/usecases/sync_issues.go`.

`core/application/usecases/syncissues/`

1. Call `issueTracker.FetchAssignedIssues()`
2. Transform using field/value mappings from schema store
3. Upsert into issue store

### Endpoint

```
POST /v1/projects/{name}/sync
```

---

## 7. Issue list endpoint

Client needs to browse synced issues.

```
GET /v1/projects/{name}/issues
```

Returns issues from the issue store, filtered by project's trackers.

---

## 8. Push back on job completion

When a job completes, update the external tracker:
- Set issue status to "done" (or equivalent mapped value)
- Add comment with PR link

This hooks into the `CompleteJob` use case from Phase 1.

---

## Verification

```bash
# Configure a Notion tracker for a project (existing endpoint)
curl -X POST localhost:8080/v1/projects/myproject/isstrackers \
  -d '{"adapter":"notion","dashboard_id":"<notion-db-id>"}'

# Discover schema
curl -X POST localhost:8080/v1/projects/myproject/discover-schema

# Sync issues
curl -X POST localhost:8080/v1/projects/myproject/sync

# List synced issues
curl localhost:8080/v1/projects/myproject/issues
```
