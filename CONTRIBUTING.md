# Contributing

These rules are **mandatory** for everyone working in this repository, including automated agents. They keep history searchable, reviews predictable, and `main` safe to ship.

## Local Git hooks ([Lefthook](https://github.com/evilmartians/lefthook))

Git does **not** install hooks from the repo by itself. After cloning, install the **lefthook** binary (pick one):

- **Go:** `go install github.com/evilmartians/lefthook@latest`
- **macOS:** `brew install lefthook`
- **Windows:** [Scoop](https://scoop.sh/) `scoop install lefthook`, or use the Go install above

Then, once at the **repository root**:

```bash
lefthook install
```

That wires Git to run the commands in `lefthook.yml` (currently the **Go** secret check: `go run -C scripts/check-secrets .`, same as CI). Disable only when intentional: `LEFTHOOK=0 git commit` or `git commit --no-verify`. **CI still enforces** the check on push if hooks are missing or bypassed.

Requirements: **Git**, **Go**, and **lefthook** on `PATH` for local pre-commit.

## Development scripts

All helper scripts live under `scripts/service/` and are Go programs. Run them from the repo root:

```bash
go run -C scripts/service/start .          # start the API server
go run -C scripts/service/workbench .    # start the Vite dev UI
go run -C scripts/service/test .         # run all unit tests
go run -C scripts/service/e2e .          # run integration tests (starts Supabase)
```

Each script loads environment from `source/service/presentation/service/.env` automatically. See [`docs/source/service/operations/environments.md`](./docs/source/service/operations/environments.md) for required variables per environment.

### Jobs feature flag (containers)

Setting `NAOKI_JOBS_ENABLED=true` in `.env` turns on the container-backed job flows (agentic / I/O). When this flag is on, `service-start` ensures the Kata Lima VM is up on **macOS, Linux, and Windows** (picking the right template for your host) before starting the server. See `[docs/dev/kata-local.md](./docs/dev/kata-local.md)` for per-OS prereqs (brew/winget/package-manager installs, nested-virt toggles).

Pass `--nolima` to `service-start` to skip the VM check — useful on hosts where containerd is already reachable natively, or in CI:

```bash
go run -C scripts/service/start . --nolima
```

When `NAOKI_JOBS_ENABLED` is unset or false, `service-start` behaves exactly as before — no VM, no containerd needed.

The workbench UI under `source/service/presentation/service/workbench/` uses its own `package.json` — run `npm install` there only when working on that frontend.

## Git workflow

Read the full guides in order when you are new to the project:


| Document                                              | What it covers                                                                       |
| ----------------------------------------------------- | ------------------------------------------------------------------------------------ |
| [Branches](./docs/contributing/branches.md)           | Branch naming, lifecycle, what not to put in branch names                            |
| [Commits](./docs/contributing/commits.md)             | Subject/body format; `**(#N)` in the subject is only the PR number** (not issue IDs) |
| [Pull requests](./docs/contributing/pull-requests.md) | Before you open a PR, title/description, merge expectations                          |


Summary:

- Branch from latest `main` using `<type>/<short-description>` (see the branches doc).
- Commits use imperative subjects; include `(#<pr-number>):` after the type once the PR exists.
- One PR = one logical change; squash merge should yield a single commit that still follows the commit rules.

Questions or exceptions go through the team; do not bypass these docs silently.