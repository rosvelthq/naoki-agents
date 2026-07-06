# Environment variables — presentation service

Copy [`source/service/presentation/service/.env.example`](../../../../../source/service/presentation/service/.env.example) to `.env` (gitignored). Use one file per environment; never point dev at prod credentials. See [Environments](../../operations/environments.md). For a minimal first run (Supabase + API only), see [local dev day 1](../../operations/local-dev-day1.md).

Load order: shell exports → optional `.env` via [`scripts/service/dotenv`](../../../../../scripts/service/dotenv/) or [`service-start`](../../../../../scripts/service/start/main.go).

Config structs: [`internal/bootstrap/config/`](../../../../../source/service/presentation/service/internal/bootstrap/config/).

## HTTP / application

| Variable | Default | Notes |
|----------|---------|-------|
| `PRESENTATION_PORT` | `:8080` | Listen port; numeric values become `:PORT`. |
| `PRESENTATION_BASE_URL` | `http://127.0.0.1:8080` | Public API base URL (scheme + host + port) for absolute links back to this service. |
| `PRESENTATION_TLS_CERT` | empty | Path to TLS certificate PEM (relative to this directory or absolute). With `PRESENTATION_TLS_KEY`, API listens with HTTPS. |
| `PRESENTATION_TLS_KEY` | empty | Path to TLS private key PEM. |
| `VITE_PROXY_TARGET` | `PRESENTATION_BASE_URL` or `http://127.0.0.1:8080` | Workbench Vite dev proxy target. Set to `https://127.0.0.1:8080` when the API uses TLS. |
| `NAOKI_ENVIRONMENT_SECURE_COOKIES` | `false` | When `true`, environment session cookies use `Secure` + CHIPS (`SameSite=None; Partitioned`) for HTTPS iframe embeds. Requires TLS on the API edge. |
| `NAOKI_ENVIRONMENT_SESSION_SECRET` | empty | **Required** when environment runtime is enabled. HMAC secret for stateless environment session tokens (`openssl rand -hex 32`). Not a Supabase JWT. |
| `NAOKI_ENVIRONMENT_DOMAIN` | `localhost` | Suffix for environment hosts (`{port}--{environmentId}.environments.<domain>`). |
| `NAOKI_ENVIRONMENT_TTL_HOURS` | `24` | Environment expiry, in hours. |
| `NAOKI_ENVIRONMENT_MOUNT_DOCKER_SOCKET` | `false` | **Never in prod — local dev only.** Binds the host `docker.sock` (read-only) into environment workloads; read-only does not limit the Docker API, so any environment container that reaches the socket controls the host. Bootstrap refuses to start with this flag unless `NAOKI_ENVIRONMENT_DOMAIN` is local (`localhost`, `*.localhost`, `127.0.0.1`); there is deliberately no production override. |
| `NAOKI_ENVIRONMENT_DOCKER_WORKSPACE_ROOT` | `/tmp/naoki-environment-workspaces` | Host workspace root used only with the socket mount above (Studio bind mounts). |
| `ORGANIZATION_INVITATION_CALLBACK` | workbench invite URL | Prefix for org invite links; token is appended. |

Optional TLS on the API edge: set `PRESENTATION_TLS_CERT` + `PRESENTATION_TLS_KEY`, use `https://` in `PRESENTATION_BASE_URL` and `VITE_PROXY_TARGET`, and `NAOKI_ENVIRONMENT_SECURE_COOKIES=true` for environment iframe CHIPS. Environment hostname, cookie scope, and prod cert strategy: [environment-tls-hostnames-decision.md](../flows/orchestrator/environment-tls-hostnames-decision.md).

## Database / Supabase

| Variable | Default | Notes |
|----------|---------|-------|
| `DATABASE_URL` | local Supabase Postgres | **Per environment.** |
| `WORKBENCH_DATABASE_URL` | — | Optional override for the workbench Vite dev server only: Node serves `GET /__workbench__/pg/idn-accounts` (reads `idn_accounts` via `pg`; never bundled for the browser). If empty, Vite falls back to `DATABASE_URL` from the same `.env`. |
| `SUPABASE_URL` | `http://127.0.0.1:54321` | Auth API base. |
| `SUPABASE_PUBLISHABLE_KEY` | — | **Required** to boot the API. Workbench/browser client only. |
| `SUPABASE_SECRET_KEY` | — | **Required for Realtime broadcast publish** (`BroadcastPublisher`). Use `SERVICE_ROLE_KEY` from `supabase status -o env` (`sb_secret_…`). Empty → workers never emit events. Do not rely on legacy anon JWT in `SUPABASE_PUBLISHABLE_KEY` for server publish — the broadcast adapter sends the secret as both `Authorization` and `apikey`. |

## GitHub App

| Variable | Notes |
|----------|-------|
| `GITHUB_APP_ID`, `GITHUB_APP_SLUG`, `GITHUB_PRIVATE_KEY_PATH` | App credentials; required for VCS registry + webhooks. |
| `GITHUB_WEBHOOK_SECRET` | Must match the GitHub App webhook secret for this deployment. |
| `GITHUB_INSTALL_STATE_SECRET` | HMAC for install `state`; rotate independently of webhook secret. |
| `GITHUB_INSTALL_SUCCESS_REDIRECT_URL` | Browser redirect after install; query params appended. Empty → JSON response (curl/smoke). |

## GitHub OAuth (user)

All of `GITHUB_OAUTH_CLIENT_ID`, `GITHUB_OAUTH_CLIENT_SECRET`, `GITHUB_OAUTH_REDIRECT_URL`, `GITHUB_OAUTH_STATE_SECRET` must be set or plan-07 surfaces stay disabled.

`GITHUB_OAUTH_REDIRECT_URL` is the **workbench** callback page, not the API. The page POSTs `code`+`state` to `/v1/integrations/github/oauth/complete` with the user's bearer. Must match the GitHub OAuth app's registered callback URL.

`GITHUB_OAUTH_STATE_SECRET` must not be reused as `GITHUB_INSTALL_STATE_SECRET`.

| Variable | Default |
|----------|---------|
| `GITHUB_OAUTH_SCOPE` | `read:user` |

## Hosted VCS

| Variable | Notes |
|----------|-------|
| `HOSTED_VCS_PROVIDER` | e.g. `github`. With `HOSTED_VCS_INSTALLATION`, registers the hosted install at startup for template-based repo creation. |
| `HOSTED_VCS_INSTALLATION` | Installation RID on the provider. |

## Workers / jobs

| Variable | Default | Notes |
|----------|---------|-------|
| `NAOKI_JOBS_ENABLED` | `false` | When false, HTTP-only — no job workers or container runtime init for jobs. |
| `NAOKI_ENVIRONMENTS_PROVIDER` | empty | `docker`, `mock`, or empty (disables job runtime). |
| `NAOKI_LLM_DEFAULT_MODEL` | legacy `NAOKI_EVAL_MODEL` if set, else empty | Default model id when a per-job model is unset. |
| `NAOKI_EVAL_MODEL` | default | `TICKETS_EVALUATION` (provider inferred from model id). |
| `NAOKI_DECOMPOSITION_MODEL` | default | `DECOMPOSITION`. |
| `NAOKI_EXECUTION_MODEL` | default | `TICKETS_EXECUTION`. |
| `NAOKI_CODE_REVIEW_MODEL` | default | `CODE_REVIEW`. |
| `NAOKI_NAOKIFILE_EVAL_MODEL` | default | `NAOKIFILE_EVALUATION`. |
| `NAOKI_EVAL_IMAGE` | adapter default | OCI image for evaluation containers. |
| `NAOKI_EVAL_WORKERS` | `3` | |
| `NAOKI_DECOMPOSITION_WORKERS` | `1` | |
| `WORKERS__EXECUTION__TOTAL_COUNT` | `1` | Max `TICKETS_EXECUTION` jobs in `RUNNING` instance-wide; also execution worker goroutine count. `0` disables execution workers. |
| `WORKERS__EXECUTION__PER_ORGANIZATION_COUNT` | `1` | Max `TICKETS_EXECUTION` jobs in `RUNNING` per organization. Clamped to `TOTAL_COUNT` at boot when greater. |
| `NAOKI_EXECUTION_MAX_TOKENS` | `10000000` | `0` disables cumulative token cap. |
| `NAOKI_EXECUTION_MAX_ITERATIONS` | `200` | |
| `NAOKI_REAPER_STALE_AGE` | `1h` | Max worker inactivity before container reaper removes a workspace (`time.ParseDuration`, e.g. `30m`, `90m`). |
| `WORKERS__CODE_REVIEW__ENABLED` | `true` | Master switch for automated code review. When `false`, no CODE_REVIEW workers spawn and no jobs are enqueued (`NAOKI_CODE_REVIEW_WORKERS` is not read, so any value is safe); opened PRs leave the ticket `IN_REVIEW` for a manual accept. |
| `NAOKI_CODE_REVIEW_WORKERS` | `2` | CODE_REVIEW pool size. Only read when `WORKERS__CODE_REVIEW__ENABLED=true`; must be a positive integer. |
| `NAOKI_CODE_REVIEW_THRESHOLD` | `70` | Minimum score for approve verdict. |
| `WORKERS__CODE_REVIEW__AUTO_MERGE` | `false` | Squash-merge all PRs for an approved review attempt when `true`; when `false` the ticket stays `IN_REVIEW` awaiting manual approval/merge. Ignored when review is disabled. Product rules: [continuous-delivery.md](../../domain/continuous-delivery.md). Legacy `NAOKI_CODE_REVIEW_AUTO_MERGE` still read with deprecation log. |
| `NAOKI_GITHUB_PUSH_QUEUE_SIZE` | `64` | Outbound GitHub push queue depth. |

`DOCKER_HOST` is read by the Docker SDK when using `NAOKI_ENVIRONMENTS_PROVIDER=docker` (optional; Docker Desktop usually needs no override).

## Assistant Chat

Routes under `/v1/chat` are registered only when `NAOKI__CHAT__ENABLED=true`. The send endpoint uses POST with SSE over `fetch`, so clients can include a JSON body and read the response stream.

All `NAOKI__CHAT__*` values are plain scalars — positive integers, `true`/`false`, or a model id string. No unit suffixes (`64K`, `2h`, `10m`, etc.).

| Variable | Default | Notes |
|----------|---------|-------|
| `NAOKI__CHAT__ENABLED` | `false` | Feature flag. When false, chat routes are not registered and return 404. |
| `NAOKI__CHAT__DEFAULT_MODEL` | empty | Default model when the request omits `model`. Requires a provider-prefixed id like `openai/gpt-4o` or `deepseek/deepseek-v4-flash`. |
| `NAOKI__CHAT__MAX_HISTORY_TOKENS` | `64000` | Token budget cap when building the prompt per message (oldest messages dropped). |
| `NAOKI__CHAT__MAX_HISTORY_MESSAGES` | `200` | Maximum messages loaded from DB into the agent loop per message. |
| `NAOKI__CHAT__MAX_MINUTES_LEASE` | `10` | Send lease expiry in minutes — outer lock on the conversation while streaming. |
| `NAOKI__CHAT__MAX_ITERATIONS` | `200` | Hard cap on agent-loop iterations (tool↔model rounds) per message. |
| `NAOKI__CHAT__MAX_MINUTES_TIMEOUT` | `10` | Hard cap on real minutes per message for the agent loop. Should be ≤ lease minutes. |

## Project secrets

| Variable | Default | Notes |
|----------|---------|-------|
| `NAOKI_PROJECT_SECRETS_KEY` | empty | Symmetric key for `project_secrets` vault. Empty disables secrets CRUD; jobs that need vault secrets may record `awaiting_configuration` at smoke/execution time. |
| `NAOKI_PROJECT_SECRETS_KEY_ID` | `v1` | Ciphertext key version for rotation. |

## OCI / image build

Local registry: `docker compose up -d compose-registry` at repo root.

| Variable | Notes |
|----------|-------|
| `NAOKI_OCI_REGISTRY` | Registry host (`host:port`). Dev example: `127.0.0.1:5051`. |
| `NAOKI_OCI_ADVERTISED_HOST` | Host for Docker **pull** ref qualification when pull DNS differs from push (`host/repo@sha256:…`). Wired into the Docker environments provider. |
| `NAOKI_OCI_REPOSITORY_PREFIX` | Repository prefix (e.g. `acme` → `acme/naoki-build` on pull). |
| `NAOKI_EVAL_IMAGE` | Default workspace image for evaluation clone environments (Docker provider boot defaults). Empty → `docker.io/library/alpine:3.20`. |
| `NAOKI_OCI_REGISTRY_PLAIN_HTTP` | Force HTTP for registry client; auto for localhost. Docker Desktop: add `insecure-registries` for the registry host. |
| `NAOKI_IMAGE_BUILD_IMPL` | empty = ECS stub; `localregistry` / `docker` = build+push to `NAOKI_OCI_REGISTRY`. |

## Logging

`NAOKI_LOG_SINK`: comma-separated `stdout`, `stderr`, `postgres`/`pg`, `cloudwatch` (stub).

| Variable | Default |
|----------|---------|
| `NAOKI_LOGGING_PG_TABLE` | `__logs` |
| `NAOKI_LOGGING_PG_GROUP`, `NAOKI_LOGGING_PG_STREAM` | optional |
| `NAOKI_LOGGING_CW_GROUP`, `NAOKI_LOGGING_CW_STREAM` | when sink includes cloudwatch |

## LLM providers

Bootstrap registers **every** adapter whose API key is set (`NAOKI_DEEPSEEK_*`, `NAOKI_OPENAI_*`, `NAOKI_ANTHROPIC_*`, `NAOKI_GEMINI_*`). Each agentic job sets only a **model id**; the app infers the provider (`gpt-*` → openai, `claude-*` → anthropic, `gemini-*` → gemini, `deepseek-*` → deepseek). Missing API key → mock (warning logged).

## SMTP

| Variable | Default | Notes |
|----------|---------|-------|
| `SMTP_HOST` | empty | Empty → invites return link in API response, no email worker. |
| `SMTP_PORT` | `587` | Local Supabase Inbucket: `54325` on `127.0.0.1` (UI `http://127.0.0.1:54325`). |
| `SMTP_USER`, `SMTP_PASSWORD` | empty | |

## Dev / CI only

| Variable | Notes |
|----------|-------|
| `NAOKI_SKIP_REPO_BLOB` | Skip GitHub blob fetch; use virtual NAOKIFILE rows. Not for production. |
| `NAOKI_SMOKE_DISABLED` | Disable post-build image smoke. |
| `NAOKI_SMOKE_NETWORK_MODE` | Docker network mode for smoke (`bridge` default). |
