# Commit messages

## Format

Use a short subject line and optional body:

```
<type>: <subject>

[optional body]
```

- **Subject**: one line, ~50–72 chars, imperative mood (“add” not “added”).
- **Body**: wrap at ~72 chars; explain what and why, not only how.

## Types

Use the same prefixes as [branch naming](./branches.md):

| Type | Use for |
|------|--------|
| `feat` | New feature |
| `fix` | Bug fix |
| `docs` | Documentation only |
| `refactor` | Refactor (no behavior change) |
| `test` | Tests only |
| `chore` | Build, tooling, deps |

## Examples

**Simple**

```
feat: add GitHub issue sync polling
```

**With body**

```
fix: retry LLM calls on timeout

Use exponential backoff (3 attempts) and surface a clear error
when all retries fail so the job can be retried later.
```

**Breaking change**

```
feat!: change job queue config schema

BREAKING CHANGE: queue config now uses "max_retries" instead of
"retry_count". Update your config files before upgrading.
```

Use `!` after the type (e.g. `feat!`) when the commit introduces a breaking change, and add a `BREAKING CHANGE:` line in the body.

## Rules

1. **One logical change per commit** — easy to revert and review.
2. **Imperative subject** — “add sync” not “adds sync” or “added sync”.
3. **No period at the end** of the subject line.
4. **Reference issues in body** — e.g. “Fixes #123” or “Related to #45” so the issue is linked.
