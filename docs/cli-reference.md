# CLI reference

```
naoki <command> [arguments]
```

## Commands

### `start`

Start the background worker. Syncs issue trackers and processes queued jobs.

```bash
naoki start
```

Requires `NAOKI_ENVS__DEEPSEEK_API_KEY`. Requires `NAOKI_ENVS__NOTION_TOKEN` if any Notion trackers are enabled.

### `project create`

Create a new project.

```bash
naoki project create <name> [--base-branch <branch>]
```

- `name` — unique project name (alphanumeric + hyphens)
- `--base-branch` — default branch for PRs (default: `main`)

### `project list`

List all projects.

```bash
naoki project list
```

### `project <name> show`

Show details of a project, including its repositories, trackers, and directives.

```bash
naoki project <name> show
```

### `project <name> delete`

Delete a project and all its associations.

```bash
naoki project <name> delete
```

---

## Repository commands

### `project <name> repository add`

Add one or more repositories to a project.

```bash
naoki project <name> repository add <ref> [<ref>...]
```

A ref is either:
- A Git URL: `git@github.com:org/repo.git`
- A local path: `/Users/me/code/repo`

### `project <name> repository list`

```bash
naoki project <name> repository list
```

### `project <name> repository remove`

```bash
naoki project <name> repository remove <ref> [<ref>...]
```

---

## Issue tracker commands

### `project <name> isstracker add`

Add one or more issue trackers.

```bash
naoki project <name> isstracker add <ref> [<ref>...]
```

Ref format: `adapter@database_id`

Currently supported adapters:
- `notion` — Notion database

Example: `notion@00000000000000000000000000000000`

### `project <name> isstracker list`

```bash
naoki project <name> isstracker list
```

### `project <name> isstracker remove`

```bash
naoki project <name> isstracker remove <ref> [<ref>...]
```

### `project <name> isstracker <ref> enable`

Enable a tracker so the sync loop starts pulling issues from it.

```bash
naoki project <name> isstracker notion@DB_ID enable
```

### `project <name> isstracker <ref> disable`

Stop pulling issues from a tracker without removing it.

```bash
naoki project <name> isstracker notion@DB_ID disable
```

### `project <name> isstracker <ref> sync:metamaps`

Rediscover the tracker's schema (field names, types, allowed values). Useful after changing the structure of your Notion database.

```bash
naoki project <name> isstracker notion@DB_ID sync:metamaps
```

---

## Directive commands

Directives give Naoki project-specific context: commands to run, conventions to follow, rules to enforce.

### `project <name> directive add`

```bash
naoki project <name> directive add <ref> [<ref>...]
```

Ref format: `kind:name`

Supported kinds:
- `command` — shell commands (e.g., `command:test_e2e`, `command:lint`)
- `convention` — coding conventions (e.g., `convention:naming`)
- `rule` — hard rules (e.g., `rule:no_any`)
- `workflow` — multi-step workflows
- `guide` — general guidance

### `project <name> directive list`

```bash
naoki project <name> directive list
```

### `project <name> directive remove`

```bash
naoki project <name> directive remove <ref> [<ref>...]
```
