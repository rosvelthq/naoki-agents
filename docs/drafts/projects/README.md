# Projects

A **project** is the top-level organizational unit in naoki-agents. It groups the resources that agents operate on.

## Structure

A project consists of:

- **Internal issue tracker** (required) — one per project; the canonical source of tasks for agents.
- **Remote issue trackers** (optional, multiple) — external trackers that sync into the internal one.
- **Repositories** (optional, multiple) — heterogeneous; each repository can have its own git manager.

## Operations

All operations are exposed as **CLI commands** and **REST endpoints** (HTTP `POST` only).

| Operation | Reference |
|-----------|-----------|
| Create a project | [project-create.md](commands/project-create.md) |
| List projects | [project-list.md](commands/project-list.md) |
| Get a project | [project-get.md](commands/project-get.md) |
| Delete a project | [project-delete.md](commands/project-delete.md) |
| Add repositories to a project | [project-repository-add.md](commands/project-repository-add.md) |
| List repositories in a project | [project-repository-list.md](commands/project-repository-list.md) |
| Remove repositories from a project | [project-repository-remove.md](commands/project-repository-remove.md) |
| Add an issue tracker to a project | [project-isstracker-add.md](commands/project-isstracker-add.md) |
| List issue trackers in a project | [project-isstracker-list.md](commands/project-isstracker-list.md) |
| Remove an issue tracker from a project | [project-isstracker-remove.md](commands/project-isstracker-remove.md) |
