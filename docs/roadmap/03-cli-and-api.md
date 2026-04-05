# Phase 3: CLI & API Surface

Human-facing commands and endpoints for managing issues in the internal tracker.

## Goal

Users and external tools can create, list, view, update, and transition issues per project. Follows the same patterns established by `naoki project` commands.

## CLI commands

All under `naoki issue` (scoped to a project via `--project` flag or config default).

| Command | Description |
|---------|-------------|
| `naoki issue create --project P --title "..." [--priority high] [--labels bug,api]` | Create a new issue |
| `naoki issue list --project P [--status todo] [--priority high] [--assignee agent]` | List issues with filters |
| `naoki issue get <id>` | Show issue details |
| `naoki issue update <id> [--title "..."] [--priority ...] [--labels ...]` | Update fields |
| `naoki issue transition <id> <status>` | Move issue to a new status |
| `naoki issue delete <id>` | Remove an issue |
| `naoki issue next --project P` | Show the next processable issue (priority queue peek) |

### Output format

- Default: table (list) or structured text (get)
- `--json` flag for machine-readable output
- Colors for status/priority in terminal

## REST API

All `POST` (matching existing API conventions).

| Endpoint | Body | Response |
|----------|------|----------|
| `/projects/{id}/issues` | `{title, description?, priority?, labels?}` | `{issue}` |
| `/projects/{id}/issues/list` | `{filter?, cursor?, limit?}` | `{issues, next_cursor}` |
| `/projects/{id}/issues/{issueId}` | — | `{issue}` |
| `/projects/{id}/issues/{issueId}/update` | `{title?, priority?, labels?}` | `{issue}` |
| `/projects/{id}/issues/{issueId}/transition` | `{status}` | `{issue}` |
| `/projects/{id}/issues/{issueId}/delete` | — | `{}` |
| `/projects/{id}/issues/next` | — | `{issue}` |

## Tasks

- [ ] Add `issue` subcommand group to CLI (presentation layer)
- [ ] Wire CLI handlers to use cases from Phase 2
- [ ] Add REST handlers to API presentation
- [ ] Input validation and error formatting (consistent with existing patterns)
- [ ] JSON output mode for all commands
- [ ] Integration tests: CLI → use case → SQLite round-trip
