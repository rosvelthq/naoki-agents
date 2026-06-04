# Local dev — day 1 (minimal)

Fast path for a solo developer who only needs the API, local Postgres, and Supabase Auth — not GitHub App, OCI registry, or root compose yet.

## Prerequisites

- **Go** and **Git**
- **Docker** (engine running — Supabase local uses it)
- **Supabase CLI** — [install guide](https://supabase.com/docs/guides/cli)

## Setup

1. Copy the presentation env template (preflight never writes your `.env`):

   ```bash
   cp source/service/presentation/service/.env.example \
      source/service/presentation/service/.env
   ```

   Local URLs and `DATABASE_URL` match this repo’s `supabase start` stack. After `supabase start`, copy keys into `.env`:

   ```bash
   supabase status -o env | grep -E '^(PUBLISHABLE_KEY|SECRET_KEY)='
   ```

   Map `PUBLISHABLE_KEY` → `SUPABASE_PUBLISHABLE_KEY`, `SECRET_KEY` → `SUPABASE_SECRET_KEY`.

2. Run minimal preflight, then start (optional):

   ```bash
   go run -C scripts/service/preflight . --minimal
   go run -C scripts/service/start . --minimal
   ```

## What `--minimal` does

| Step | Full preflight | Minimal |
|------|----------------|---------|
| `.env` | Must exist | Must exist; `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY` required |
| `GITHUB_PRIVATE_KEY_PATH` | Required | Skipped |
| Docker engine | Version + context | Same |
| Insecure registry (`127.0.0.1:5051`) | Checked | Skipped |
| Supabase local stack | Start if needed | Same |
| Root compose (mailpit, registry) | Started | Skipped |

If local keys ever change after `supabase db reset` or a new linked project, compare `supabase status -o env` with `.env.example` and update your `.env` manually.

## Jobs after minimal setup

`--minimal` does not configure Docker **insecure-registries** or root compose (`mailpit-smtp`, `compose-registry`). With `NAOKI_JOBS_ENABLED=true` and `NAOKI_ENVIRONMENTS_PROVIDER=docker`, run full preflight before relying on worker containers:

```bash
go run -C scripts/service/preflight .
```

## When to run full preflight

```bash
go run -C scripts/service/preflight .
```

You will need a readable GitHub App PEM, Docker **insecure-registries** for `NAOKI_OCI_REGISTRY`, and compose services. On failure, preflight prints a JSON example and a docs link for your OS.

## Next steps

- [Environment variables](../presentation/service/configuration.md)
- [Environments](./environments.md)
- Workbench: `npm install` under `source/service/presentation/service/workbench/`, then `go run -C scripts/service/workbench .`
