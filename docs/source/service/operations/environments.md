# Service environments (dev / staging / prod)

Operational guide aligned with **Plan 05 — Entornos** — keep test installs and secrets out of production data.

**Scope:** Naoki service (`source/service/presentation/service`), GitHub App install + webhooks, Postgres. Client apps have their own env split; mirror the same discipline there.

## 1. GitHub Apps (recommended: one app per environment)


| Practice                                         | Why                                                                                                                             |
| ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------- |
| **Separate GitHub App** per dev / staging / prod | Distinct **App ID**, **private key**, and **webhook secret** per env. Avoids cross-wiring callback URLs and webhook signatures. |
| Same app, different URLs only                    | Only if GitHub settings and your risk tolerance allow it; misconfiguration is easier (wrong secret, wrong callback domain).     |


Each app needs its own:

- **Webhook secret** — must match `EXTERNALS__GITHUB__WEBHOOK_SECRET` for that deployment.
- **Callback URL** — user redirect after install must hit the **same** environment’s API (see §4).
- **Private key** — path via `EXTERNALS__GITHUB__PRIVATE_KEY_PATH` (PEM on disk or secret mount); never commit the file (see `lefthook.yml` for the local pre-commit check).

## 2. Environment variables

Copy `source/service/presentation/service/.env.example` per environment. Variable reference: [presentation service configuration](../presentation/service/configuration.md). **Do not reuse** production values in staging or local dev.

**Day-1 local setup** (API + Supabase only, no GitHub App or compose yet): [local-dev-day1.md](./local-dev-day1.md).

From the **repository root**, `go run -C scripts/service/dotenv .` prints `export …` lines for the presentation `.env` only (for example `eval "$(go run -C scripts/service/dotenv .)"` in your shell). Use `go run -C scripts/service/dotenv . json` for JSON. Pass `-file` to point at another `.env`. [`service-start`](../../../../scripts/service/start/main.go) shells out to this tool when merging file keys into the API process environment.

| Variable                              | Per-environment?                                                              |
| ------------------------------------- | ----------------------------------------------------------------------------- |
| `INTERNAL__DATABASE_URLS__PRIMARY`                        | **Yes** — separate DB (or isolated Supabase project) per env.                 |
| `EXTERNALS__SUPABASE__*`                          | **Yes** — tied to the same “logical” env as the DB.                           |
| `EXTERNALS__GITHUB__APP__ID`                       | **Yes** (if using separate apps).                                             |
| `EXTERNALS__GITHUB__APP__SLUG`                     | **Yes** (slug differs per GitHub App).                                        |
| `EXTERNALS__GITHUB__PRIVATE_KEY_PATH`             | **Yes** — different key file per app.                                         |
| `EXTERNALS__GITHUB__WEBHOOK_SECRET`               | **Yes** — rotating prod’s secret must **not** change staging’s.               |
| `EXTERNALS__GITHUB__INSTALL_STATE_SECRET`         | **Yes** — HMAC for install `state`; rotate independently of webhook secret.   |
| `EXTERNALS__GITHUB__INSTALL_SUCCESS_REDIRECT_URL` | **Yes** — front-end origin for that env (e.g. local workbench vs staging UI). |


The **Go** tool (`scripts/check-secrets`) runs **locally on `git commit`** via **[Lefthook](https://github.com/evilmartians/lefthook)** (`lefthook install` once per clone) to catch PEM bodies and `.env` files. The CI workflows are outside the published repository.

## 3. Database

- **Dev / staging:** synthetic data or **anonymized** dumps — no production PII or tokens.
- **Migrations:** apply the same migration set everywhere (`vcs_installations` and related schema). Avoid ad-hoc prod-only DDL; that hides drift until deploy.

## 4. Callbacks and webhooks

Register **public URLs** in each GitHub App that point only to that environment:


| GitHub setting                                | Typical value                                                |
| --------------------------------------------- | ------------------------------------------------------------ |
| User authorization / setup callback (install) | `https://<api-host>/v1/integrations/github/install/callback` |
| Webhook delivery URL                          | `https://<api-host>/v1/webhooks/github`                      |


Local dev often uses **ngrok** (or similar) so GitHub can reach your machine; use a **dev app** with that URL, not production’s.

**Verify** webhook delivery with the secret configured for **that** env (signature must validate with the same `EXTERNALS__GITHUB__WEBHOOK_SECRET` the service loads).

## 5. Exit checklist (plan-05)

- Installing the app against **staging** creates/updates rows only in the **staging** database (not prod).
- Rotating **`EXTERNALS__GITHUB__WEBHOOK_SECRET` in production** does not require changing staging’s secret, and staging webhooks still validate after its own secret rotation.
- No PEM files or `.env` with real secrets are committed (local hooks and `.gitignore`).

**Next:** project acceptance checklist (internal plan-06) once environments are wired.