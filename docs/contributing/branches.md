# Branch naming

Branch names must be readable in lists and logs. Follow this page for every new branch.

## Format

Use lowercase, ASCII letters, digits, hyphens only, and a required type prefix:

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

Do not invent new top-level prefixes without team agreement.

## Rules

1. **Short names** — a few hyphenated words; no full sentences, no spaces.
2. **No issue IDs, PR numbers, or ticket keys in the branch name** — put the PR number in [commit subjects](./commits.md) as `(#N)` once the PR exists; put issue links in commits or the PR description.
3. **Branch from `main`** — create the branch from the latest `main` (or the repository default branch).
4. **One logical change per branch** — one reviewable unit; do not mix unrelated fixes and features.
5. **ASCII only** — avoid emoji and non-ASCII in branch names for tooling compatibility.

## Lifecycle

- Create the branch when you start work; do not commit directly to `main` unless policy says otherwise.
- Update with `main` (rebase or merge) before opening or updating a PR so CI runs on current code.
- Delete the branch after the PR is merged, or when the work is abandoned and the branch is obsolete.
