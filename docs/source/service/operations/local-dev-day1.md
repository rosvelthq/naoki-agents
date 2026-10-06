# Local dev — day 1 (minimal)

Fast path for a solo developer who only needs the API, local Postgres, and Supabase Auth — not GitHub App, OCI registry, or root compose yet.

## Prerequisites

- **Go** and **Git**
- **Docker** (engine running — Supabase local uses it)
- **Supabase CLI** — [install guide](https://supabase.com/docs/guides/cli)

## Setup

1. Copy the presentation env template (preflight never writes your `.env`):

   ```bash
   cp source/service/presentation/service/.env.example.yaml \
      source/service/presentation/service/.env
   ```

   Or use `.env.example` for flat `SHEXPORT` format. Local URLs and `INTERNAL__DATABASE_URLS__PRIMARY` match this repo’s `supabase start` stack. After `supabase start`, copy keys into `.env`:

   ```bash
   supabase status -o env | grep -E '^(PUBLISHABLE_KEY|SECRET_KEY)='
   ```

   Map `PUBLISHABLE_KEY` → `EXTERNALS__SUPABASE__PUBLISHABLE_KEY`, `SECRET_KEY` → `EXTERNALS__SUPABASE__SECRET_KEY`.

2. Run minimal preflight, then start (optional):

   ```bash
   go run -C scripts/service/preflight . --minimal
   go run -C scripts/service/start . --minimal
   ```

## What `--minimal` does

| Step | Full preflight | Minimal |
|------|----------------|---------|
| `.env` | Must exist | Must exist; `INTERNAL__DATABASE_URLS__PRIMARY`, `EXTERNALS__SUPABASE__URL`, `EXTERNALS__SUPABASE__PUBLISHABLE_KEY` required |
| `GITHUB_PRIVATE_KEY_PATH` | Required | Skipped |
| Docker engine | Version + context | Same |
| Insecure registry (`127.0.0.1:11032`) | Checked | Skipped |
| Supabase local stack | Start if needed | Same |
| Root compose (mailpit, registry) | Started | Skipped |

If local keys ever change after `supabase db reset` or a new linked project, compare `supabase status -o env` with `.env.example` and update your `.env` manually.

## Jobs after minimal setup

`--minimal` does not configure Docker **insecure-registries** or root compose (`mailpit-smtp`, `compose-registry`). With `INTERNAL__JOBS__ENABLED=true` and `INTERNAL__ENVIRONMENT__PROVIDER=docker`, run full preflight before relying on worker containers. Autonomous ticket evaluation also requires `INTERNAL__JOBS__AGENTIC__ENABLED=true` (default `false`):

```bash
go run -C scripts/service/preflight .
```

## When to run full preflight

```bash
go run -C scripts/service/preflight .
```

You will need a readable GitHub App PEM, Docker **insecure-registries** for `INTERNAL__OCI__REGISTRY`, and compose services. On failure, preflight prints a JSON example and a docs link for your OS.

## Next steps

- [Environment variables](../presentation/service/configuration.md)
- [Environments](./environments.md)
- Workbench: `npm install` under `source/service/presentation/service/workbench/`, then `go run -C scripts/service/workbench .`
