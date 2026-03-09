# Branch naming

## Format

Use lowercase, hyphens, and a short type prefix:

```
<type>/<short-description>
```

**Examples**

- `feat/sync-issues-from-github`
- `fix/retry-on-llm-timeout`
- `docs/contributing-rules`
- `refactor/agent-runner-loop`
- `chore/update-deps`

## Types

| Prefix | Use for |
|--------|--------|
| `feat/` | New features or user-facing behavior |
| `fix/` | Bug fixes |
| `docs/` | Documentation only (no code) |
| `refactor/` | Code changes that don’t fix bugs or add features |
| `test/` | Adding or changing tests only |
| `chore/` | Build, tooling, deps, config (no app logic) |

## Rules

1. **Keep names short** — a few words; no full sentences.
2. **No issue IDs in the branch name** — put them in the PR title/description or commit message.
3. **Branch from `main`** — create your branch from the latest `main` (or the default branch).
4. **One logical change per branch** — easier to review and revert.

## Lifecycle

- Create the branch when you start work.
- Keep it updated with `main` (rebase or merge) before opening a PR.
- Delete the branch after the PR is merged (or when it’s clearly abandoned).
