# Commit messages

These rules apply to every commit. Squash-merged PRs should produce a single commit on `main` that still follows this page.

## Subject line

Use a short subject line and optional body:

```
<type>(#<pr-number>): <subject>
```

or, before the PR exists:

```
<type>: <subject>
```

- **Subject**: one line, ~50–72 characters, imperative mood (“add” not “added”).
- **Body**: wrap at ~72 characters; explain what and why, not only how.

### PR number in the subject

When the pull request number is known, **you must** put it in parentheses immediately after the type:

```
fix(#132): retry LLM calls on timeout
feat(#45): add GitHub issue sync polling
```

Rules:

1. **Only a PR number** may appear in those parentheses — the number of the pull request on GitHub (or your host’s equivalent). Use the form `(#N)` (hash + digits).
2. **Do not** put issue numbers, ticket IDs, or other references inside the parentheses on the subject line. Those belong in the **body** (see below).
3. If the PR does not exist yet, omit the parentheses and add `(#N)` in a follow-up amend or when squashing, once the PR is open.

Wrong:

```
fix(JIRA-42): …          ← not a PR number in ()
fix(#issue-132): …       ← issue-style id in ()
```

Right:

```
fix(#132): …             ← 132 is the PR number
feat: add sync           ← OK before PR exists; add (#N) later
```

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

**With PR number (preferred once the PR exists)**

```
fix(#132): retry LLM calls on timeout
```

**Simple (before PR number is known)**

```
feat: add GitHub issue sync polling
```

**With body**

```
fix(#88): retry LLM calls on timeout

Use exponential backoff (3 attempts) and surface a clear error
when all retries fail so the job can be retried later.

Fixes #123
```

**Breaking change**

```
feat!(#200): change job queue config schema

BREAKING CHANGE: queue config now uses "max_retries" instead of
"retry_count". Update your config files before upgrading.
```

Use `!` after the type (e.g. `feat!(#200):`) when the commit introduces a breaking change, and add a `BREAKING CHANGE:` line in the body.

## Rules

1. **One logical change per commit** — easy to revert and review.
2. **Imperative subject** — “add sync” not “adds sync” or “added sync”.
3. **No period** at the end of the subject line.
4. **Parentheses on the subject line are only for the PR number** — `(#N)` as above; never for issue-only or ticket IDs.
5. **Issues and tickets in the body** — e.g. `Fixes #123`, `Related to #45`, or your tracker’s closing syntax, so the issue links correctly without overloading the subject.
