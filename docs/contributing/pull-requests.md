# Pull requests

Treat this page as required reading before you open a PR. It ties together [branches](./branches.md) and [commits](./commits.md).

## Before opening

1. Branch from the latest `main` and follow [branch naming](./branches.md).
2. Commits follow [commit conventions](./commits.md), including **PR number `(#N)` in the subject** once the PR number is known (see below).
3. The project builds and tests pass locally (or you note known gaps explicitly in the description).
4. **One PR = one logical change** — no unrelated refactors, no drive-by formatting sweeps mixed with feature work.

## Title

Match commit subject style:

```
<type>: <short description>
```

Examples: `feat: GitHub issue sync`, `fix: LLM timeout retries`, `docs: add contributing rules`.

After the PR is created, **update the title** to include the PR number in parentheses after the type, same rule as [commit messages](./commits.md):

```
<type>(#<pr-number>): <short description>
```

Example: `fix(#132): LLM timeout retries` — here **132 must be this PR’s number**, not an issue number.

Do not put issue-only references in the `(#…)` segment; link issues in the description or commit body (`Fixes #…`).

## Description

Include all of the following unless truly not applicable:

1. **What** — short summary of the change.
2. **Why** — motivation or context (link issues with `Fixes #123` / `Related to #…` as appropriate).
3. **How** — approach at a high level if the diff is not self-explanatory.
4. **Checklist** (use when it helps reviewers):
   - [ ] Tests added or updated
   - [ ] Docs updated if behavior or configuration changed
   - [ ] Breaking changes called out (or confirm none)

## Review

- Push additional commits on the same branch to address feedback; avoid rewriting published history unless the team agrees.
- Keep the PR small; split work into multiple PRs when reviews would otherwise be huge.

### PR scope (effort, not job kind)

Split work by **cohesive effort** — one reviewable change with a clear rollback story (see `.context/memory.md` L-JOB-01). Do **not** default to “one PR per `job.Kind`”; a single PR may touch several kinds when they share one deliverable (e.g. `JobDispatchService` + all enqueue call sites).

Epic **#54** (`refactor/cleaning-and-scaffolds`) was one such cross-cutting PR: shared scaffold (`application/library`, `jobenqueue`, worker layout) landed together so `main` stayed stable for follow-ups.

## Merge

- Prefer **squash merge** for a linear `main` history unless the team standard says otherwise.
- The squashed commit message **must** follow [commit messages](./commits.md): include `(#N)` with **this PR’s number** in the subject.
- Delete the branch after merge.

## What not to do

- Do not open a PR with failing CI or a known broken state without stating that in the description and why.
- Do not mix unrelated refactors or style-only churn with functional changes; use a separate PR.
- Do not force-push after review has started unless reviewers expect it.
