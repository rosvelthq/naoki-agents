# Environment browser auth (workbench iframe)

Ticket environments are shown in a workbench iframe at the **public environment host** (`{port}--{environmentId}.environments.<domain>` — a single DNS label under the shared suffix, so one wildcard certificate `*.environments.<domain>` covers every environment), with the app served at `/` (no path prefix).

## Supported model

1. Workbench POSTs to `POST /v1/environments/{id}/open` (same-origin via Vite proxy).
2. Response HTML auto-POSTs to `POST /_naoki/session` on the environment host with the user's **Supabase access token** (bootstrap only).
3. Edge validates the Supabase JWT **and enforces `environment:read` on the environment's project** (no permission → uniform `404`, same as unknown ids; not `RUNNING` → `502`, only reachable after authz), then mints a **environment-only HMAC session token** bound to `(account_id, environment_id)` and sets it in a **host-only** HttpOnly cookie (no `Domain` attribute) on the exact `{port}--{environmentId}` host.
4. Reverse proxy validates the environment token on every request (stateless HMAC), checks RBAC **before reporting any operational state** (404 for no permission, only then 502 for not-running), and forwards to the container.

**Single bootstrap path:** cookies are minted only from `POST /_naoki/session`. Stray `?access_token=` on the environment host is redirected away without minting.

Requires **HTTPS** on the API edge and workbench when using cross-origin iframe embed (`NAOKI_ENVIRONMENT_SECURE_COOKIES`, CHIPS: `Secure` + `SameSite=None` + `Partitioned`).

Prod/dev TLS hostname and cookie trade-offs: [environment-tls-hostnames-decision.md](./environment-tls-hostnames-decision.md).

Env: `NAOKI_ENVIRONMENT_SESSION_SECRET` (shared across API replicas; rotate to invalidate all environment cookies). See `.env.example`.

## Why we do not use HTTP + same-origin `/environment/{id}/…`

We **removed** the same-origin embed path (`/environment/{environmentId}/…` proxied through the workbench/API host). It is not supported.

| Problem | Detail |
|--------|--------|
| Root-relative assets | Frameworks emit `/_next/…`, `/assets/…`, etc. Those resolve against the workbench origin unless every HTML/JS/CSS response is rewritten or the app is configured with a non-root `basePath`. |
| Fragile rewriting | gzip-compressed HTML, `Link` preload headers, lazy chunks, and runtime `fetch`/`import()` bypass simple prefix injection. |
| Not the real URL | The environment app does not run at `/`; behaviour diverges from production and from “Open in tab”. |
| Two auth surfaces | Same-origin embed tempted a second cookie scope on `/environment/…` instead of one clear environment-host session. |

The public host model keeps the container view identical to opening the environment in a tab, at the cost of TLS + environment-subdomain routing + CHIPS for iframe cookies.

## Session cookie security

| Property | Behaviour |
|----------|-----------|
| Cookie value | HMAC-signed environment token (`aud=naoki-environment`), **not** the Supabase JWT |
| Scope | Host-only (no `Domain`) — sent exclusively to the exact `{port}--{environmentId}` host that minted it; other ports of the same environment bootstrap their own cookie via `POST /open` (Codespaces/Vercel model) |
| Binding | Token claim `eid` must match environment id from `Host`; routing uses port from `Host` for upstream |
| API reuse | Environment tokens are rejected by normal `/v1/*` auth (Supabase JWKS only) |
| Stateless | Any API replica can verify with `NAOKI_ENVIRONMENT_SESSION_SECRET`; no session store |
| TTL | 1 hour (`EnvironmentAccessCookieMaxAge`) |

If an environment workload is compromised, an attacker gets a **single-host** credential (one port of one environment; the HMAC claim additionally pins the environment id) — not refresh tokens or general API access. A malicious preview never receives another host's cookie: host-only scoping means the browser simply does not send it cross-host, and CHIPS partitioning keeps iframe cookies isolated per embedding site.
