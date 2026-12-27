# Contributing

Naoki is archived and no longer takes contributions. These are the rules it was built with.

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

That wires Git to run the commands in `lefthook.yml` (currently the Go secret check and staged `go mod tidy` validation). Disable only when intentional: `LEFTHOOK=0 git commit` or `git commit --no-verify`. The CI workflows are outside the published repository.

Requirements: **Git**, **Go**, and **lefthook** on `PATH` for local pre-commit.

## Development scripts

**Default:** run helpers with **[GoDo](https://github.com/MY-RV/godo)** (`v0.2+`) from the repo root. [`godo.yaml`](./godo.yaml) catalogs two-token commands (`<source> <command>` → under `scripts/`).

```bash
godo service preflight              # local dev preflight (Supabase + Docker + compose)
godo service preflight --minimal    # day-1: .env + Supabase only (see local-dev-day1.md)
godo service down                   # stop compose + Supabase (use -compose-only / -supabase-only)
godo service start                  # preflight, then start the API server
godo service workbench              # start the Vite dev UI
godo service test                   # run all unit tests
godo service e2e                    # run integration tests (starts Supabase)
godo --preview service seed demo    # print the expanded command without running
```

**Fallback** (godo not on `PATH`): `go run -C scripts/<source>/<command> .` — same tokens and args.

The preflight, start, workbench, E2E, seed, and jobsgen helpers load `source/service/presentation/service/.env` automatically. See [`docs/source/service/operations/environments.md`](./docs/source/service/operations/environments.md) for required variables per environment.

### `service-preflight`

Standalone script (`scripts/service/preflight`):

1. **Presentation `.env`** — file must exist. Full preflight accepts PEM data in `EXTERNALS__GITHUB__PRIVATE_KEY` or a readable PEM file via `EXTERNALS__GITHUB__PRIVATE_KEY_PATH`.
2. **`supabase` and `docker` on PATH** — install hints are OS-aware where possible.
3. **Docker engine** — `docker version` / `docker info`; verifies `INTERNAL__OCI__REGISTRY` (default `127.0.0.1:11032`) is an active insecure registry in the engine config (Docker Desktop → Docker Engine → `insecure-registries`).
4. **Supabase local stack** — if not ready, runs `supabase start` and waits for status env.
5. **Root `docker-compose.yml`** — ensures `mailpit-smtp` and `compose-registry` are up (`docker compose up -d` after Supabase, because compose uses the Supabase Docker network).

Long-running steps (`supabase start`, `docker compose up`) stream logs on the terminal **alternate screen** when supported (checklist stays on the main screen; logs are dropped on success). Set `NAOKI_PREFLIGHT_NO_ALT=1` to disable. If the step fails, output remains visible.

`service-start` shells out to it unless you pass `--skip-preflight`:

```bash
godo service start --skip-preflight
godo service start --minimal    # day-1 preflight only
```

**Day-1 / solo setup:** [`docs/source/service/operations/local-dev-day1.md`](./docs/source/service/operations/local-dev-day1.md) — copy `.env.example` → `.env`, then `--minimal` skips GitHub PEM, insecure-registry, and compose. Preflight does not modify `.env`.

Job workers still need a reachable Docker daemon when `INTERNAL__JOBS__ENABLED=true` and `INTERNAL__POD__DRIVER=docker`; preflight does not start Lima/Kata VMs.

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