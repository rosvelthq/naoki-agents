# Environment browser auth (workbench iframe)

Ticket environments are shown in a workbench iframe at the **public environment host** (`{crockford(endpointUUID)}.naoki.{domain}`). The endpoint UUID is encoded as one Crockford Base32 DNS label, so one wildcard certificate `*.naoki.{domain}` covers every endpoint. The app is served at `/` (no path prefix).

## Supported model

1. Workbench POSTs to `POST /v1/environments/{id}/open` (same-origin via Vite proxy).
2. Response HTML mints a host-only session on the **entry** host (`POST /_naoki/session`), which returns HTML that iframe-POSTs sibling `/_naoki/session` while **top-level is already the entry host**. That puts CHIPS Partitioned cookies in the correct partition for both workbench iframe embed and Open-in-tab. Do not mint siblings from the API/workbench document — those cookies land in the wrong partition and tab XHR to gateway/identity fails with 401.
3. Edge validates the environment HMAC token on every request (stateless), checks RBAC **before reporting any operational state** (404 for no permission, only then 502 for not-running), and forwards to the container.
4. **`/auth/*` is session-public** on environment hosts (Keycloak OIDC discovery/authorize/token). Browser SPAs on sibling hosts can reach the IdP without that host's cookie; CORS still reflects only sibling origins of the same environment. Non-`/auth` app routes still require the host-only session cookie. Unauthenticated `/auth/*` callers still get a uniform **404** when the environment is not running (no 502 leak of operational state).

**Single bootstrap path:** cookies are minted only from `POST /_naoki/session`. Stray `?access_token=` on the environment host is redirected away without minting.

Requires **HTTPS** on the API edge and workbench when using cross-origin iframe embed (`INTERNAL__ENVIRONMENT__SECURE_COOKIES`, CHIPS: `Secure` + `SameSite=None` + `Partitioned`).

Prod/dev TLS hostname and cookie trade-offs: [environment-tls-hostnames-decision.md](./environment-tls-hostnames-decision.md).

Env: `INTERNAL__ENVIRONMENT__SESSION_SECRET` (shared across API replicas; rotate to invalidate all environment cookies). See `.env.example`.

## Why multi-host session bootstrap

Ticket environments often expose **several** public hosts (gateway, identity, UIs). Host-only cookies intentionally do not travel across those hosts (see TLS decision record). Opening only the entry host left sibling hosts at `401`, which browsers surface as a CORS failure on OIDC discovery/token calls.

Bootstrap therefore mints a cookie on **each** endpoint when the environment is opened (iframe POSTs + entry form POST), still without a zone-wide `Domain=` cookie.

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
| Scope | Host-only (no `Domain`) — sent exclusively to the exact endpoint host that minted it. Opening an environment bootstraps **all** endpoint hosts via parallel `POST /_naoki/session` (workbench CORS), so sibling-host XHR (OIDC) works without a zone-wide cookie |
| Binding | Routing uses the endpoint UUID from `Host`; token claim `eid` must match the environment that owns that endpoint |
| Sibling CORS | `Origin` that resolves to another endpoint of the same environment may preflight without a cookie; credentialed GETs/POSTs still require that host's cookie. Upstream CORS headers are replaced because the edge rewrites `Origin` to localhost for container dev guards |
| API reuse | Environment tokens are rejected by normal `/v1/*` auth (Supabase JWKS only) |
| Stateless | Any API replica can verify with `INTERNAL__ENVIRONMENT__SESSION_SECRET`; no session store |
| TTL | 1 hour (`EnvironmentAccessCookieMaxAge`) |

If an environment workload is compromised, an attacker gets a **single-host** credential (one port of one environment; the HMAC claim additionally pins the environment id) — not refresh tokens or general API access. A malicious preview never receives another host's cookie: host-only scoping means the browser simply does not send it cross-host, and CHIPS partitioning keeps iframe cookies isolated per embedding site.
