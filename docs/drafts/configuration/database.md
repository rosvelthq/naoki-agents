# Database model

Model derived from the entities exposed by the API and the CLI.

## Entities

### Project

| Field | Type | Notes |
|-------|------|-------|
| `name` | string | Unique identifier for the project |
| `base_branch` | string | Default branch for git operations (e.g. `main`, `develop`) |

A project groups N repositories, N remote isstrackers, N directives, and 1 internal isstracker.

### Repository

Belongs to a project (N:1). **Hetero** property: each repository can have its own git-manager.

| Field | Type | Notes |
|-------|------|-------|
| `local_path` | string | Absolute path on the local filesystem |
| `remote` | string | Git remote URL (SSH) |

When adding a repository, a `ref` is used which can be a local path (`/Users/usr/foo`) or an SSH URL (`git@github.com:org/bar.git`). If remote, naoki clones it and assigns a `local_path` under `$NAOKI_ROOT/src/repositories/`.

### Isstracker (remote)

Belongs to a project (N:1). Synchronizes with the internal isstracker.

| Field | Type | Notes |
|-------|------|-------|
| `adapter` | string | Platform type (e.g. `notion`) |
| `database_id` | string | Identifier of the database on the remote platform |

The `ref` uses the format `adapter@database_id` (e.g. `notion@00000000000000000000000000000000`).

### Internal isstracker

One per project. Created implicitly when the project is created. Remote isstrackers synchronize into it.

### Directive

Belongs to a project (N:1). Stores context that agents read before working on the project: what commands to run, what conventions to follow, what rules to respect, how workflows operate, and how to interact with specific tools or integrations.

| Field | Type | Notes |
|-------|------|-------|
| `kind` | string | One of: `command`, `convention`, `rule`, `workflow`, `guide` |
| `name` | string | Identifier within the kind (e.g. `test_e2e`, `error_handling`, `jira`) |
| `content` | string | The directive body — a shell command, a convention description, a rule statement, a workflow explanation, or a reference guide |

The pair `(kind, name)` is unique within a project.

The `ref` uses the format `kind:name` (e.g. `command:test_e2e`, `rule:no_any`, `guide:jira`).

**Kinds**:

- `command` — executable commands the agent should use. Examples: `test_e2e` ("npx playwright test"), `test_unit` ("go test ./..."), `build` ("make build"), `lint` ("npm run lint").
- `convention` — patterns and practices the project follows. Examples: `error_handling` ("Use AppError class, never throw raw Error"), `naming` ("PascalCase for components, camelCase for utilities").
- `rule` — hard constraints the agent must respect. Examples: `no_any` ("Never use the any type in TypeScript"), `no_orm_raw` ("Never write raw SQL, always use the ORM query builder").
- `workflow` — how processes work in the project. Examples: `deploy` ("Merge to develop triggers staging deploy via GitHub Actions"), `review` ("All PRs require one approval before merge").
- `guide` — operational knowledge about how to interact with a specific tool, integration, or subsystem. Longer-form than other kinds: includes field mappings, API patterns, gotchas, and examples. Examples: `jira` (custom field IDs, sprint operations, JQL queries, known quirks), `stripe` (webhook handling, test mode keys, idempotency patterns), `prisma` (migration workflow, seeding, schema conventions).

## Relationships

```
Project 1──N Repository
Project 1──N Isstracker (remote)
Project 1──1 Isstracker (internal)
Project 1──N Directive
```
