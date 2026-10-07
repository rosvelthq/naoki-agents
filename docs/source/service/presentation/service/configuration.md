# Environment variables — presentation service

**Source of truth:** [`.env.example.yaml`](../../../../../source/service/presentation/service/.env.example.yaml) — nested YAML under `PRESENTATION`, `INTERNAL`, and `EXTERNALS`. Flat env names use `__` between sections.

**Local config file:** always `source/service/presentation/service/.env` (gitignored), regardless of format. Copy one of:

| Example | Format header | Use when |
|---------|---------------|----------|
| [`.env.example.yaml`](../../../../../source/service/presentation/service/.env.example.yaml) | `# FORMAT: YAML` | Nested YAML (recommended) |
| [`.env.example`](../../../../../source/service/presentation/service/.env.example) | `# FORMAT: SHEXPORT` | Flat `export KEY=value` lines |

Use one file per environment; never point dev at prod credentials. See [Environments](../../operations/environments.md). For a minimal first run (Supabase + API only), see [local dev day 1](../../operations/local-dev-day1.md).

**Loading:** the presentation service reads `env.GetString` (process env plus the current in-memory **appvars** domain revision). Process env wins unless the database row has `override=true`. The `.env` file is parsed by [`scripts/service/dotenv`](../../../../../scripts/service/dotenv/) (also used by [`service-start`](../../../../../scripts/service/start/main.go), [`service-e2e`](../../../../../scripts/service/e2e/), [`service-workbench`](../../../../../scripts/service/workbench/)). First line declares the format:

```text
# FORMAT: DOTENV|SHEXPORT|YAML
```

| Format | Use |
|--------|-----|
| `DOTENV` | `KEY=value` lines (default when the header is omitted) |
| `SHEXPORT` | `export KEY=value` shell style (see `.env.example`) |
| `YAML` | Nested tree under `PRESENTATION` / `INTERNAL` / `EXTERNALS` (same shape as `.env.example.yaml`) |

Canonical env names are always UPPER with `__` between sections (e.g. `INTERNAL__CHAT__ENABLED`). A single `_` inside a key is a compound name, not a section (`PUBLISHABLE_KEY`, `INVITATION_CALLBACK`).

In Go config code, colon paths are a readable alias: `env.GetString("INTERNAL:CHAT:ENABLED")` resolves `INTERNAL__CHAT__ENABLED`. Opaque material (PEMs, etc.) uses `env.GetBytes`: inline bytes, or a value starting with `file:` to read from disk.

Load order: shell exports → config file via `service-dotenv` / `service-start` (file values overlay shell when start merges).

Config structs: [`internal/bootstrap/config/`](../../../../../source/service/presentation/service/internal/bootstrap/config/).

## HTTP / application

| Variable | Default | Notes |
|----------|---------|-------|
| `PRESENTATION__API__PORT` | `:8080` | Listen port; numeric values become `:PORT`. |
| `PRESENTATION__API__BASE_URL` | `http://127.0.0.1:8080` | Public API base URL (scheme + host + port) for absolute links back to this service. |
| `PRESENTATION__API__TLS__CERT` | empty | TLS cert material (`env.GetBytes`): PEM body or `file:/path/to.pem`. With `TLS__KEY`, API listens with HTTPS. |
| `PRESENTATION__API__TLS__KEY` | empty | TLS key material (`env.GetBytes`): PEM body or `file:/path/to.pem`. |
| `PRESENTATION__WORKBENCH__VITE__PROXY_TARGET` | `PRESENTATION__API__BASE_URL` or `http://127.0.0.1:8080` | Workbench Vite dev proxy target. |
| `INTERNAL__ENVIRONMENT__SECURE_COOKIES` | `false` | When `true`, environment session cookies use `Secure` + CHIPS for HTTPS iframe embeds. |
| `INTERNAL__ENVIRONMENT__SESSION_SECRET` | empty | **Required** when environment runtime is enabled (`openssl rand -hex 32`). |
| `INTERNAL__ENVIRONMENT__DOMAIN` | `localhost` | Parent domain after `.naoki.`. Hosts are `{id}.naoki.{DOMAIN}` (local `*.naoki.localhost`; stage `*.naoki.stg.rosvelt.com`; prod `*.naoki.rosvelt.com`). |
| `INTERNAL__ENVIRONMENT__TTL_HOURS` | `24` | Environment expiry, in hours. |
| `INTERNAL__ENVIRONMENT__MOUNT_DOCKER_SOCKET` | `false` | **Local dev only.** See `.env.example.yaml` comments. |
| `INTERNAL__ENVIRONMENT__DOCKER_WORKSPACE_ROOT` | `/tmp/naoki-environment-workspaces` | Host workspace root with socket mount. |
| `PRESENTATION__ORGANIZATION__INVITATION_CALLBACK` | workbench invite URL | Prefix for org invite links; token is appended. |

Optional TLS: `PRESENTATION__API__TLS__*` + `https://` base URL + `INTERNAL__ENVIRONMENT__SECURE_COOKIES=true`. See [environment-tls-hostnames-decision.md](../flows/orchestrator/environment-tls-hostnames-decision.md).

## Database / Supabase

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__DATABASE_URLS__PRIMARY` | local Supabase Postgres | **Per environment.** |
| `PRESENTATION__WORKBENCH__DATABASE_URL` | — | Optional workbench-only override; falls back to `INTERNAL__DATABASE_URLS__PRIMARY`. |
| `EXTERNALS__SUPABASE__URL` | `http://127.0.0.1:11021` | Auth API base. |
| `EXTERNALS__SUPABASE__PUBLISHABLE_KEY` | — | **Required** to boot the API. |
| `EXTERNALS__SUPABASE__SECRET_KEY` | — | **Required for Realtime broadcast publish.** Use `SERVICE_ROLE_KEY` from `supabase status -o env`. |

### Cloud Postgres URL

Hosted Supabase: use the pooler on **`:6543`** (transaction mode). Session mode (`:5432`) is capped by `pool_size` and fails under worker load (`EMAXCONNSESSION`). Local stays `127.0.0.1:11022`.

## Authentication (HTTP)

OTP login is always on. Password routes are **opt-in** (default off):

| Variable | Default | Registers |
|----------|---------|-----------|
| `INTERNAL__AUTH__SIGNUP_ENABLED` | `false` | `POST /v1/auth/signup` |
| `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED` | `false` | `POST /v1/auth/login` |

Active public auth routes by default: `POST /v1/auth/otp`, `POST /v1/auth/otp/verify`, `POST /v1/auth/refresh`.

Details: [otp-only-production](../flows/auth/otp-only-production.md).

## GitHub App

| Variable | Notes |
|----------|-------|
| `EXTERNALS__GITHUB__APP__ID`, `EXTERNALS__GITHUB__APP__SLUG` | App credentials. |
| `EXTERNALS__GITHUB__PRIVATE_KEY` | PEM material via `env.GetBytes`: inline PEM, or `file:/path/to.pem`. |
| `EXTERNALS__GITHUB__PRIVATE_KEY_PATH` | Legacy bare path; ignored when `PRIVATE_KEY` is set. Prefer `PRIVATE_KEY=file:…`. |
| `EXTERNALS__GITHUB__WEBHOOK_SECRET` | GitHub App webhook secret. |
| `EXTERNALS__GITHUB__INSTALL_STATE_SECRET` | HMAC for install `state`. |
| `EXTERNALS__GITHUB__INSTALL_SUCCESS_REDIRECT_URL` | Browser redirect after install. |

## GitHub OAuth (user)

All of `EXTERNALS__GITHUB__OAUTH__CLIENT_ID`, `CLIENT_SECRET`, `REDIRECT_URL`, `STATE_SECRET` must be set or plan-07 surfaces stay disabled.

`EXTERNALS__GITHUB__OAUTH__REDIRECT_URL` is the **workbench** callback page, not the API.

| Variable | Default |
|----------|---------|
| `EXTERNALS__GITHUB__OAUTH__SCOPE` | `read:user` |

## Hosted VCS

| Variable | Notes |
|----------|-------|
| `EXTERNALS__HOSTED__VCS__PROVIDER` | e.g. `github`. |
| `EXTERNALS__HOSTED__VCS__INSTALLATION` | Installation RID on the provider. |

## Workers / jobs

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__JOBS__ENABLED` | `false` | When false, HTTP-only — no job workers. |
| `INTERNAL__JOBS__AGENTIC__ENABLED` | `false` | Enables autonomous ticket evaluation after a ticket becomes workable. Independent from the jobs runtime switch. |
| `INTERNAL__JOBS__DRIVER` | `pgsql` | Job queue store: `pgsql` (PRIMARY tables) or `memory` (process-local, non-durable). Domain data always uses PRIMARY. Invalid values fail boot. |
| `INTERNAL__ENVIRONMENT__PROVIDER` | empty | `docker`, `mock`, `aws-lambda`, or empty. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__ENDPOINT` | empty | Required when provider is `aws-lambda` (local facade or API GW). Local-first: `http://127.0.0.1:8088`. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__EXECUTION_ENDPOINT` | same as ENDPOINT | Optional Exec broker base URL. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__API_KEY` | empty | `x-api-key` for deployed API GW; usually empty for local_server. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__REQUEST_TIMEOUT` | `15s` | HTTP client timeout to the provisioner. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__POLL_INTERVAL` | `2s` | Boot/destroy poll interval. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__PROVISION_TIMEOUT` | `3m` | Max wait for env `running`. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__DELETE_TIMEOUT` | `3m` | Max wait for destroy 404. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__DEFAULT_PORT` | `8022` | Fallback when Boot config has no `Ports`. |
| `INTERNAL__ENVIRONMENT__AWS_LAMBDA__TTL_MINUTES` | `120` | Sent as provisioner `ttlMinutes`. |
| `INTERNAL__LLM__DEFAULT_MODEL` | empty | Default model when per-job model unset. |
| `PRESENTATION__WORKERS__EVALUATION__MODEL` | default | `TICKETS_EVALUATION`. |
| `PRESENTATION__WORKERS__DECOMPOSITION__MODEL` | default | `DECOMPOSITION`. |
| `PRESENTATION__WORKERS__EXECUTION__MODEL` | default | `TICKETS_EXECUTION`. |
| `PRESENTATION__WORKERS__CODE_REVIEW__MODEL` | default | `CODE_REVIEW`. |
| `PRESENTATION__WORKERS__NAOKIFILE_EVAL__MODEL` | default | `NAOKIFILE_EVALUATION`. |
| `PRESENTATION__WORKERS__EVALUATION__IMAGE` | adapter default | OCI image for evaluation. |
| `PRESENTATION__WORKERS__EVALUATION__WORKERS` | `3` | |
| `PRESENTATION__WORKERS__DECOMPOSITION__WORKERS` | `1` | |
| `PRESENTATION__WORKERS__EXECUTION__WORKERS` | `1` | Max `TICKETS_EXECUTION` in `RUNNING` instance-wide; `0` disables. |
| `PRESENTATION__WORKERS__EXECUTION__PER_ORGANIZATION_WORKERS` | `1` | Per-org cap; clamped to `WORKERS` at boot. |
| `PRESENTATION__WORKERS__EXECUTION__MAX_TOKENS` | `10000000` | |
| `PRESENTATION__WORKERS__EXECUTION__MAX_ITERATIONS` | `200` | |
| `PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK` | `1h` | Execution agent wall-clock watchdog. Overridable via `apv_entries`. |
| `INTERNAL__JOBS__REAPER_STALE_AGE` | `1h` | Container reaper stale age. |
| `PRESENTATION__WORKERS__CODE_REVIEW__ENABLED` | `true` | Master switch for automated code review. When `false`, no CODE_REVIEW workers spawn and no jobs are enqueued (`PRESENTATION__WORKERS__CODE_REVIEW__WORKERS` is not read, so any value is safe); opened PRs leave the ticket `IN_REVIEW` for a manual accept. |
| `PRESENTATION__WORKERS__CODE_REVIEW__WORKERS` | `2` | CODE_REVIEW pool size. Only read when `PRESENTATION__WORKERS__CODE_REVIEW__ENABLED=true`; `0` also disables review. |
| `PRESENTATION__WORKERS__CODE_REVIEW__THRESHOLD` | `70` | Minimum score for approve verdict. |
| `PRESENTATION__WORKERS__CODE_REVIEW__AUTO_MERGE` | `false` | Squash-merge all PRs for an approved review attempt when `true`; when `false` the ticket stays `IN_REVIEW` awaiting manual approval/merge. Ignored when review is disabled. Product rules: [continuous-delivery.md](../../domain/continuous-delivery.md). |
| `EXTERNALS__GITHUB__PUSH_QUEUE_SIZE` | `64` | Outbound GitHub push queue depth. |

`DOCKER_HOST` is read by the Docker SDK when using `INTERNAL__ENVIRONMENT__PROVIDER=docker` (optional; Docker Desktop usually needs no override).

## Billing

Catalog, entitlements, and subscription HTTP when `INTERNAL__BILLING__ENABLED=true`. Organization create still writes a local Free `bil_subscriptions` row when the flag is off.

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__BILLING__ENABLED` | `false` | Feature flag. Registers `/v1/billing/*`, Stripe webhook, and seat-sync worker when true. When false, quota enforcement is unlimited and does not run `COUNT`. |
| `INTERNAL__BILLING__DEFAULT_PLAN_CODE` | `free` | Catalog code used for the local Free row. Required even when billing is off. |
| `EXTERNALS__STRIPE__SECRET_KEY` | empty | Stripe secret key. Required when billing is enabled. Never logged. Value `sk_test_naoki_mock` wires the in-process mock adapter (e2e). |
| `EXTERNALS__STRIPE__WEBHOOK_SECRET` | empty | Stripe webhook signing secret. Required when billing is enabled. Never logged. |
| `INTERNAL__BILLING__CHECKOUT_SUCCESS_URL` | empty | Absolute Checkout success URL. Required when enabled; `https` except `http://localhost` in test. |
| `INTERNAL__BILLING__CHECKOUT_CANCEL_URL` | empty | Absolute Checkout cancel URL. Same URL rules. |
| `INTERNAL__BILLING__PORTAL_RETURN_URL` | empty | Absolute Customer Portal return URL. Same URL rules. |

## Assistant Chat

Routes under `/v1/chat` when `INTERNAL__CHAT__ENABLED=true`.

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__CHAT__ENABLED` | `false` | Feature flag. |
| `INTERNAL__CHAT__DEFAULT_MODEL` | empty | Provider-prefixed id, e.g. `deepseek/deepseek-v4-flash`. |
| `INTERNAL__CHAT__MAX_HISTORY_TOKENS` | `64000` | Token budget per message. |
| `INTERNAL__CHAT__MAX_HISTORY_MESSAGES` | `200` | DB messages loaded per message. |
| `INTERNAL__CHAT__MAX_MINUTES_LEASE` | `10` | Send lease expiry (minutes). Must be ≥ wall-clock timeout. |
| `INTERNAL__CHAT__MAX_ITERATIONS` | `200` | Agent-loop iterations cap. |
| `INTERNAL__CHAT__MAX_MINUTES_TIMEOUT` | `10` | Wall-clock cap per message (interactive Q&A; shorter than sessions). |

## Interactive sessions

Session tickets (`INTERNAL__SESSIONS__ENABLED=true`). After each turn a sync persist sub-agent analyzes the dirty tree and commit+pushes (or rejects) before the turn is marked done. Persist is always attempted; failure falls back to emergency force-push.

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__SESSIONS__ENABLED` | `false` | Feature flag. |
| `INTERNAL__SESSIONS__DEFAULT_MODEL` | empty | Provider-prefixed id when the request omits `model`. |
| `INTERNAL__SESSIONS__MAX_HISTORY_TOKENS` | `64000` | Token budget for session history. |
| `INTERNAL__SESSIONS__MAX_HISTORY_MESSAGES` | `200` | DB messages loaded per turn. |
| `INTERNAL__SESSIONS__MAX_MINUTES_LEASE` | `65` | Send lease expiry (minutes). Must cover the turn (≥ wall-clock). Overridable via `apv_entries`. |
| `INTERNAL__SESSIONS__MAX_ITERATIONS` | `200` | Principal agent-loop iterations cap. |
| `INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT` | `60` | Agent wall-clock cap per turn (1h watchdog). Chat stays at 10m. Rewrite via `apv_entries` + reload. |
| `INTERNAL__SESSIONS__ENV_TTL_HOURS` | `6` | Environment TTL for session workspaces. |
| `INTERNAL__SESSIONS__PERSIST_AGENT_MODEL` | empty | Optional persist sub-agent model; empty → turn model → `DEFAULT_MODEL`. |
| `INTERNAL__SESSIONS__STATE_MODEL` | empty | Optional model of the session state keeper (one call per turn, after it); empty → `PRESENTATION__WORKERS__NAOKIFILE_EVAL__MODEL` → `INTERNAL__LLM__DEFAULT_MODEL` → turn model. |
| `INTERNAL__SESSIONS__PERSIST_AGENT_TIMEOUT_MINS` | `5` | Persist sub-agent wall-clock cap. |

## Agentic Chat

`POST /v1/threads/{threadId}/agentic` when `INTERNAL__AGENTIC__ENABLED=true`. Mentions an ACTIVE org agent on a **STANDARD** ticket thread; the turn runs async and replies via realtime broadcast. Also requires org permission `agentic:use` and project `tickets:update`.

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__AGENTIC__ENABLED` | `false` | Feature flag. |
| `INTERNAL__AGENTIC__DEFAULT_MODEL` | empty | Provider-prefixed id when the request omits `model`. |
| `INTERNAL__AGENTIC__MAX_HISTORY_TOKENS` | `64000` | Token budget for thread history fed to the loop. |
| `INTERNAL__AGENTIC__MAX_HISTORY_MESSAGES` | `200` | DB messages loaded from the thread. |
| `INTERNAL__AGENTIC__MAX_ITERATIONS` | `100` | Agent-loop iterations cap. |
| `INTERNAL__AGENTIC__MAX_MINUTES_TIMEOUT` | `60` | Agent wall-clock cap per turn (1h; same watchdog as sessions). Overridable via `apv_entries`. |
| `INTERNAL__AGENTIC__MAX_MINUTES_LEASE` | `65` | Turn lease expiry (minutes). Must cover the turn (≥ wall-clock). |

## MCP (external servers + OAuth)

| Variable | Default | Notes |
|----------|---------|-------|
| `EXTERNALS__MCP__ENABLED` | `true` | Master switch for remote MCP clients. |
| `EXTERNALS__MCP__ALLOW_PRIVATE` | `false` | When `true`, MCP/OAuth HTTP clients may dial private/loopback addresses (local only). |
| `EXTERNALS__MCP__OAUTH__STATE_SECRET` | empty | Empty → MCP OAuth start/complete disabled (static/header servers still work). |
| `EXTERNALS__MCP__OAUTH__CALLBACK_REDIRECT_URL` | empty | Workbench page the public API callback bounces to after consent. |
| `EXTERNALS__MCP__OAUTH__GOOGLE__CLIENT_ID` | empty | Pre-registered Google OAuth client for Drive MCP (AS has no DCR). |
| `EXTERNALS__MCP__OAUTH__GOOGLE__CLIENT_SECRET` | empty | Pair with `CLIENT_ID`; prefer Secrets Manager in stage/prod. |

## Project encryption (`wsp_variables` sensitive + MCP headers)

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__SECRETS__PROJECT__KEY` | empty | Symmetric pgcrypto key for sensitive `wsp_variables` / ticket overlays and MCP `headers_cipher` (and OAuth token columns). Empty → plaintext-only variables; sensitive upsert/resolve and header secrets fail. |
| `INTERNAL__SECRETS__PROJECT__KEY_ID` | `v1` | Ciphertext key version stored on sensitive variable rows. |

## App vars (`apv_`)

Runtime configuration is one atomic domain revision with two views of the same database state: the dotenv-compatible loader matrix (`apv_fnload_llms`, `apv_fnload_usdconv`, `apv_fnload_usdcred`, plus scalar entries) and the typed financial catalog consumed by model limits and usage metering. The PostgreSQL adapter reads both inside one `REPEATABLE READ` transaction. Every active PEAK window has its own matrix key (for example `PEAK_010000_040000`) with `TIER`, `UTC_ACTIVE_START`, and `UTC_ACTIVE_END`; CPM field names use the same `CPM_*` vocabulary as the typed catalog. Credit matrix entries use the credit row UUID as their stable key, and publish `EXCLUSIVE_TO_MODEL_ID` when the policy is model-specific; no key is inferred from the related model. Model names may repeat across releases: `published_at` is inclusive and `retired_at` is exclusive, and catalog administration closes the prior revision. Loaders and typed readers never choose the newest equivalent row to hide an overlap; ambiguous active revisions reject publication or remain explicitly `catalog_ambiguous` and unpriced. A provider model that has never existed in the catalog may use adapter fallback limits; a known but not-yet-published or retired model may not. The intentional priorities `PEAK > OFF_PEAK` and model-specific credit > base credit remain deterministic. Catalog rows are configuration and may be corrected directly; usage calculations are append-only. `orc_llm_usage_message_effective` joins raw tokens to the latest appended calculation, so reports immediately reflect a successor calculation while retaining the business `priced_at` and operator `reason`. Catalog misses remain explicitly `unpriced`; provider float estimates are never used as billable cost. Boot keys (`DATABASE_URL`, KEK, this reload secret) stay in real env. Provider base URLs, default models, model limits and prices rebuild on reload without a deploy.

| Variable | Default | Notes |
|----------|---------|-------|
| `INTERNAL__APPVARS__RELOAD_SECRET` | empty | Read only from process env during boot; the database overlay cannot replace it. Empty → `POST /internal/appvars/reload` returns 404. Set it to authenticate that route through `X-Appvars-Reload-Secret`. Scalar and financial snapshots also refresh at each UTC hour. |

`POST /internal/appvars/reload` publishes the current database revision into the in-memory overlay and LLM registry.

## OCI / image build

| Variable | Notes |
|----------|-------|
| `INTERNAL__OCI__REGISTRY` | Registry host (`127.0.0.1:11032` dev). |
| `INTERNAL__OCI__ADVERTISED_HOST` | Pull ref qualification when DNS differs. |
| `INTERNAL__OCI__REPOSITORY_PREFIX` | e.g. `naoki/dev`. |
| `INTERNAL__OCI__REGISTRY_PLAIN_HTTP` | Force HTTP for registry client. |
| `INTERNAL__OCI__IMAGE_BUILD_IMPL` | `localregistry` / `docker` or ECS stub. |

## Logging

`INTERNAL__LOGGING__SINK`: comma-separated `stdout`, `stderr`, `postgres`/`pg`, `cloudwatch`.

| Variable | Default |
|----------|---------|
| `INTERNAL__LOGGING__PG__TABLE` | `__logs` |
| `INTERNAL__LOGGING__PG__GROUP`, `INTERNAL__LOGGING__PG__STREAM` | optional |
| `INTERNAL__LOGGING__CW__GROUP`, `INTERNAL__LOGGING__CW__STREAM` | when sink includes cloudwatch |

## LLM providers

Connections are dynamic (W3807). Prefer appvars / env under `EXTERNALS__LLMS__*`:

| Key | Notes |
|-----|-------|
| `EXTERNALS__LLMS_ENUM` | Autogen list of connection ids (from `apv_fnload_llms` when `ADAPTER` is set). |
| `EXTERNALS__LLMS__{CONNECTION}__ADAPTER` | `gemini_native` \| `openai_compat` \| `anthropic_messages` |
| `EXTERNALS__LLMS__{CONNECTION}__DEFAULT_MODEL` | Connection fallback api-model (legacy `__MODEL` still accepted). |
| `EXTERNALS__LLMS__{CONNECTION}__BASE_URL` | Optional host override. |
| `EXTERNALS__LLMS__{CONNECTION}__API_KEY` | Express / OpenAI-style auth. |
| `EXTERNALS__LLMS__{CONNECTION}__PROJECT` + `__LOCATION` | Regional Vertex (Bearer/ADC); both required together. |
| `EXTERNALS__LLMS__{CONNECTION}__ACCESS_TOKEN` | Optional static Bearer (tests / short-lived inject). |

Legacy process-env vendors still boot when keys are present: `EXTERNALS__{DEEPSEEK\|OPENAI\|ANTHROPIC\|GEMINI}__API_KEY` (and `__BASE_URL` / `__MODEL`). Missing credentials → that connection is omitted; strict routing errors instead of a silent mock on prefixed refs.

**Model refs:** `{connection}/{api-model}` (case-insensitive connection; canonical UPPER with `-`→`_`). Example: `vertex-us-east1/gemini-3.8-flash`. Product defaults (`INTERNAL__*__DEFAULT_MODEL`) should use the same shape once cut over.
## SMTP

Invites and outbound notifications go out over SMTP: local Mailpit by default, Resend (`smtp.resend.com`) as the relay for deployed environments. Auth emails are Supabase's and are not affected.

Resend needs the API key: `USER` without `PASSWORD` leaves email disabled (logged on boot) rather than failing every send on auth. Stage/prod keep `HOST` commented in `terraform/vars/*.tfvars` until `EXTERNALS__SMTP__PASSWORD` exists in Secrets Manager and is listed in `secret_keys`.

| Variable | Default | Notes |
|----------|---------|-------|
| `EXTERNALS__SMTP__HOST` | empty | Empty → no email worker. Resend: `smtp.resend.com`. |
| `EXTERNALS__SMTP__PORT` | `587` | `465` → implicit TLS; anything else upgrades via STARTTLS when advertised. Local Inbucket/Mailpit: `11025` (stays plaintext). |
| `EXTERNALS__SMTP__USER`, `EXTERNALS__SMTP__PASSWORD` | empty | Resend: user is the literal `resend`, password is the API key (`re_…`). A user without a password disables sending. |
| `INTERNAL__OUTBOUND__NOTIFY__FROM`, `INTERNAL__OUTBOUND__NOTIFY__TO` | | Invite email defaults. `FROM` must be on a Resend-verified domain (`no-reply@example.com`). Empty `FROM` falls back to `EXTERNALS__SMTP__USER` only when that is an address. |

## Dev / CI only

| Variable | Notes |
|----------|-------|
| `INTERNAL__DEV__SKIP_REPO_BLOB` | Skip GitHub blob fetch (virtual NAOKIFILE). |
| `INTERNAL__SMOKE__DISABLED` | Disable post-build image smoke. |
| `INTERNAL__SMOKE__NETWORK_MODE` | Docker network mode for smoke. |
| `INTERNAL__SMOKE__DIAG` | Verbose smoke diagnostics (`1` / `true`). |
| `INTERNAL__TAVILY__API_KEY` | Web search tool API key. |
