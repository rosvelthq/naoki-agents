# Contributing

These rules are **mandatory** for everyone working in this repository, including automated agents. They keep history searchable, reviews predictable, and `main` safe to ship.

## Git workflow

Read the full guides in order when you are new to the project:

| Document | What it covers |
|----------|----------------|
| [Branches](./docs/contributing/branches.md) | Branch naming, lifecycle, what not to put in branch names |
| [Commits](./docs/contributing/commits.md) | Subject/body format; **`(#N)` in the subject is only the PR number** (not issue IDs) |
| [Pull requests](./docs/contributing/pull-requests.md) | Before you open a PR, title/description, merge expectations |

Summary:

- Branch from latest `main` using `<type>/<short-description>` (see the branches doc).
- Commits use imperative subjects; include `(#<pr-number>):` after the type once the PR exists.
- One PR = one logical change; squash merge should yield a single commit that still follows the commit rules.

Questions or exceptions go through the team; do not bypass these docs silently.
