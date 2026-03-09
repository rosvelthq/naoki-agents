# Pull requests

## Before opening

1. Branch from latest `main` and follow [branch naming](./branches.md).
2. Commits follow [commit conventions](./commits.md).
3. Code builds and tests pass locally.
4. No unrelated changes — one PR = one logical change (feature, fix, or refactor).

## Title

Use the same style as commit subjects:

```
<type>: <short description>
```

Examples: `feat: GitHub issue sync`, `fix: LLM timeout retries`, `docs: add contributing rules`.

Optionally include issue ID: `feat: GitHub issue sync (#12)`.

## Description

Include:

1. **What** — brief summary of the change.
2. **Why** — reason or context (e.g. “Fixes #123” or “Part of sync work”).
3. **How** — high-level approach if it’s not obvious from the diff.
4. **Checklist** (optional but useful):
   - [ ] Tests added/updated
   - [ ] Docs updated if needed
   - [ ] No breaking changes (or they’re called out)

## Review

- Address review comments with new commits on the same branch (no force-push of shared branches unless agreed).
- Keep the PR small; split large work into several PRs when possible.

## Merge

- Prefer **squash merge** for a clean `main` history, unless the team prefers merge commits.
- Delete the branch after merge.

## What not to do

- Don’t open a PR with failing CI or known broken state.
- Don’t mix unrelated refactors or style fixes in a feature PR; use a separate PR.
- Don’t force-push after review has started unless the team is fine with it.
