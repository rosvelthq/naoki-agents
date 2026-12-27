Naoki is archived. These are the rules it was built with.

# Agent instructions

Human and AI contributors must follow the same Git and review rules.

## Required reading

1. **[CONTRIBUTING.md](./CONTRIBUTING.md)** — entry point; links to the full rules below.
2. **[docs/contributing/](./docs/contributing/)** — authoritative detail:
   - [Branch naming](./docs/contributing/branches.md)
   - [Commit messages](./docs/contributing/commits.md) — subject line `(#N)` is **only** for the **pull request** number once it exists
   - [Pull requests](./docs/contributing/pull-requests.md)

## Codebase

- **Language / layout**: Go, hexagonal architecture under `source/service/` (domain → ports → usecases/services → adapters → presentation). Prefer existing patterns over new abstractions.
- **Changes**: Match surrounding style; keep diffs focused on the task; do not refactor unrelated code.

## Safety

- Do not exfiltrate secrets or commit credentials.
- Prefer read-only inspection before destructive Git or shell operations; confirm scope when deleting files or rewriting history.
