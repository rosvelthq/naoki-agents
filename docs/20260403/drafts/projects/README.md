# Projects

A **project** is the top-level organizational unit in naoki-agents. It groups the resources and context that agents need to work on a codebase.

## Structure

A project consists of:

- **Base branch** (required) — the default branch for git operations (`main`, `develop`, etc.).
- **Internal issue tracker** (required) — one per project; the canonical source of tasks for agents.
- **Remote issue trackers** (optional, multiple) — external trackers that sync into the internal one.
- **Repositories** (optional, multiple) — heterogeneous; each repository can have its own git manager.
- **Directives** (optional, multiple) — context entries that tell agents how the project works: commands to run, conventions to follow, rules to respect, and workflows to understand.

## Directives

Directives are how you teach Naoki about a project. Instead of relying on the agent to discover everything by reading the codebase, directives provide explicit context that the agent loads before starting work.

There are five kinds:

| Kind | Purpose | Example |
|------|---------|---------|
| `command` | Shell commands the agent should use | `test_e2e` → "npx playwright test" |
| `convention` | Patterns and practices to follow | `error_handling` → "Use AppError, never throw raw Error" |
| `rule` | Hard constraints the agent must respect | `no_any` → "Never use the any type in TypeScript" |
| `workflow` | How processes work in the project | `deploy` → "Merge to develop triggers staging deploy" |
| `guide` | How to interact with a tool, integration, or subsystem | `jira` → field mappings, sprint operations, JQL queries, gotchas |

The first four kinds are typically short (a sentence or a paragraph). Guides are longer: they teach the agent how to deal with something specific — an external API, a library, a subsystem — including field mappings, usage patterns, gotchas, and examples. Think of a guide as the knowledge a senior engineer passes along when onboarding someone onto a specific integration.

Each directive has a `kind`, a `name` (unique within the kind for that project), and `content`. The agent reads all directives for a project before starting any phase of the pipeline.

The `ref` format is `kind:name` (e.g. `command:test_e2e`, `rule:no_any`).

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
| Add directives to a project | [project-directive-add.md](commands/project-directive-add.md) |
| List directives in a project | [project-directive-list.md](commands/project-directive-list.md) |
| Remove directives from a project | [project-directive-remove.md](commands/project-directive-remove.md) |
