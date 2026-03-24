# Database model

Model derived from the entities exposed by the API and the CLI.

## Entities

### Project

| Field | Type | Notes |
|-------|------|-------|
| `name` | string | Unique identifier for the project |

A project groups N repositories, N remote isstrackers, and 1 internal isstracker.

### Repository

Belongs to a project (N:1). **Hetero** property: each repository can have its own git-manager.

| Field | Type | Notes |
|-------|------|-------|
| `localPath` | string | Absolute path on the local filesystem |
| `remote` | string | Git remote URL (SSH) |

When adding a repository, a `ref` is used which can be a local path (`/Users/usr/foo`) or an SSH URL (`git@github.com:org/bar.git`). If remote, naoki clones it and assigns a `localPath` under `$NAOKI_ROOT/src/repositories/`.

### Isstracker (remote)

Belongs to a project (N:1). Synchronizes with the internal isstracker.

| Field | Type | Notes |
|-------|------|-------|
| `adapter` | string | Platform type (e.g. `notion`) |
| `databaseId` | string | Identifier of the database on the remote platform |

The `ref` uses the format `adapter@databaseId` (e.g. `notion@00000000000000000000000000000000`).

### Internal isstracker

One per project. Created implicitly when the project is created. Remote isstrackers synchronize into it.

## Relationships

```
Project 1──N Repository
Project 1──N Isstracker (remote)
Project 1──1 Isstracker (internal)
```
