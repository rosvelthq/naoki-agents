# Environment TLS, hostnames, and cookies — decision record

Status: **implemented** (2026-07), with the hostname format **superseded**. Flat single-label hosts, one zone wildcard, and host-only cookies still apply. See the browser auth guide for the current hostname format.

Related: [environment-browser-auth.md](./environment-browser-auth.md), [configuration.md](../../presentation/service/configuration.md).

## Decision

| Aspect | Choice |
|--------|--------|
| **Public host** | `{port}--{environmentId}.naoki.<domain>` — single DNS label under the shared suffix (`--` is unambiguous: UUIDs never contain consecutive hyphens) |
| **TLS** | One wildcard `*.naoki.<domain>` for the entire zone — one issuance regardless of environment count (dev: single `mkcert` cert; prod: single ACME wildcard via DNS-01) |
| **Session cookie** | **Host-only** (no `Domain` attribute): sent exclusively to the exact host that minted it. HMAC token claim still pins `environment_id` |
| **Cross-port session** | Each port host bootstraps its own cookie through the existing `POST /open` → auto-POST `/_naoki/session` flow (the workbench already re-runs it per endpoint). One platform session, silent per-host mints — the Codespaces / Vercel preview model |

## Context

X.509 wildcard matching ([RFC 9525](https://www.rfc-editor.org/info/rfc9525)) allows `*` only as the **complete left-most label**, and `*.*.…` SANs are [not issuable](https://issues.chromium.org/issues/40512542). The previous dotted host shape (`{port}.{environmentId}.naoki.<domain>`) therefore could never be covered by a zone wildcard — it required a certificate **per environment** (`*.{environmentId}.naoki.<domain>`).

At target scale (up to ~1M concurrent previews) per-environment issuance is not viable:

- Let's Encrypt: ~50 **new** certificates per registered domain per week (rate limit, operational blocker).
- Cloudflare for SaaS or similar per-hostname certs: linear cost per hostname (≈ $100k/mo at 1M).
- Any per-lifecycle issuance churns DNS APIs and cert stores at environment create/destroy rate.

The dotted shape existed to support a cookie `Domain={environmentId}.naoki.<domain>` shared across the environment's ports. That trilemma — zone wildcard TLS, dotted hosts, domain-scoped cookie — has no solution; we dropped the domain-scoped cookie instead of the wildcard.

## Cookie security model (preserved and strengthened)

| Property | Behaviour |
|----------|-----------|
| Isolation between environments | Stronger than before: cookie is host-only, never sent to any other host (previously shared across the environment's port subdomains) |
| Malicious-preview cookie theft | Cookie is `HttpOnly` + host-only + CHIPS-partitioned in iframes; a compromised preview can only ever see its own single-host credential, whose HMAC claim pins its own `environment_id` |
| Shared session across ports | Functional, not literal: the workbench bootstraps each port host via `POST /open`; no re-auth UX |
| Token binding | Unchanged — HMAC `eid` must match the environment id parsed from `Host`; RBAC on every request |
| No API reuse | Unchanged — environment tokens rejected by `/v1/*` auth (Supabase JWKS only) |

**Known trade-off:** a deep link straight to a non-entry endpoint host without going through the workbench answers 401 until bootstrapped. Opening via the workbench mints host-only cookies on **all** endpoints of that environment (parallel `POST /_naoki/session`), so sibling-host browser calls (e.g. OIDC discovery) work without a zone-wide `Domain=` cookie.

## TLS per horizon

| Horizon | Setup |
|---------|-------|
| **Dev** | `mkcert -cert-file environment.pem -key-file environment-key.pem "*.naoki.localhost" localhost 127.0.0.1 ::1` — no interstitials, iframe embeds work first load |
| **Prod** | One ACME wildcard `*.naoki.<domain>` (DNS-01, auto-renew ~90 days). No per-environment issuance, no rate-limit exposure, environment lifecycle never touches TLS |

## Rejected alternatives

| Alternative | Why rejected |
|-------------|--------------|
| Per-environment cert `*.{environmentId}.…` (ACME on create) | LE rate limits and issuance churn at scale; TLS coupled to environment lifecycle |
| `Domain=.naoki.<domain>` shared cookie | Cookie sent to **every** environment host in the zone; cross-environment leakage surface |
| `{environmentId}.…` only, ports routed internally (no port in DNS) | Viable later; loses distinct per-port browser URLs, larger product change than needed now |
| Dynamic per-SNI leaf certs minted at the edge (dev) | Unnecessary once the host is a single label; wildcard is simpler and has prod parity |
| HTTP environment hosts | Breaks `Secure`/CHIPS iframe session model (explicitly rejected earlier) |

## Known limitation — subdomain-based multi-tenant apps

An app that routes by subdomain (`{tenant}.myapp.com`) cannot exercise that routing through a preview host: `{tenant}.{port}--{envId}.naoki.<domain>` is neither parsed by the proxy nor covered by the zone wildcard (same limitation as GitHub Codespaces and Vercel previews; **also true of the previous dotted scheme**, which required exactly `{port}.{envId}` and had no working TLS at all).

If this becomes a product requirement, the direction is an **opt-in per environment** (e.g. `subdomains: true` in NAOKICOMPOSE) so the cost is paid only by environments that need it:

| Piece | Approach |
|-------|----------|
| Host shape | `{tenant}--{port}--{envId}.naoki.<domain>` stays under the zone wildcard; proxy splits on the two rightmost `--` tokens (UUID never contains `--`) |
| App contract | Proxy passes the tenant label (e.g. `X-Forwarded-Tenant`, or a documented `NAOKI_TENANT_BASE` env var) — most multi-tenant frameworks accept a configurable root domain |
| True sub-subdomains (`{tenant}.{port}--{envId}.…`) | Dev: on-demand SNI leaf certs signed by the mkcert root. Prod: on-demand ACME wildcard `*.{port}--{envId}.naoki.<domain>` for opted-in environments only — per-env issuance cost applies to the few that need it, not the fleet |

## References

- [Let's Encrypt rate limits](https://letsencrypt.org/docs/rate-limits/)
- [Chromium — no `*.*` in SAN](https://issues.chromium.org/issues/40512542)
- GitHub Codespaces port forwarding (`{name}-{port}.app.github.dev`) and Vercel preview auth (`_vercel_jwt` per-host) — same flat-host + per-host cookie model
