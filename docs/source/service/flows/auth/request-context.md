# Request context (auth + organization middleware)

Every protected API call passes through middleware defined in `routes.go` and `internal/middleware/`.

## Auth middleware

**File:** `adapters/httpapi/platform/internal/middleware/auth.go`

```
Authorization: Bearer <access_token>
  → AuthProvider.ValidateToken
  → account injected: authctx.WithAccount(ctx, acct)
```

Missing/invalid token → `401`. Handlers read account id from context (never from body).

## Organization middleware

**File:** `internal/middleware/organization.go`

Applies to paths mounted under org scope (projects, org detail, tickets, threads, jobs).

```
X-Organization-Id: <uuid>
  → OrganizationRepository membership check for authenticated account
  → org id in context
```

Wrong or non-member org → `403` / `404` (handler-dependent).

## Permission middleware

Factory: `platform.PermissionMiddleware(enforcer)` → `requirePerm` (org), `requirePrjPerm` (project), and `requireOwner`.

Resolves resource + action (e.g. `projects/create`, `project/read`) against org/project roles before the handler runs.

`RequireOwner` reads the account from `authctx` and the org from `CurrentOrganization`, then calls `PermissionEnforcer.IsOwner`. Missing account → `401`. Not owner → `403`. Enforcer error → `500`.

Owner-only chain:

```
Recovery → authMw → orgMw → requireOwner → handler
```

Used by `GET /v1/billing/subscription`, `POST /v1/billing/checkout`, and `POST /v1/billing/portal`. Any member may call `GET /v1/billing/entitlements`. The catalog `GET /v1/billing/plans` is auth-only (no org header).

## Route tiers (summary)

| Tier | Example paths | Headers |
|------|---------------|---------|
| Public | `/healthz`, `/v1/auth/otp`, `/v1/auth/otp/verify`, `/v1/auth/refresh`, webhooks; optionally `/v1/auth/signup` and `/v1/auth/login` when `INTERNAL__AUTH__*` flags are on | — |
| Auth only | `/v1/me/organizations`, install start/callback, template list, `GET /v1/billing/plans` | Bearer |
| Org scoped | `/v1/projects/...`, `/v1/tickets/...`, `GET /v1/billing/entitlements` | Bearer + `X-Organization-Id` |
| Org scoped + owner | `/v1/billing/subscription`, `/v1/billing/checkout`, `/v1/billing/portal` | Bearer + `X-Organization-Id` + owner |

**Exception:** GitHub App install start/callback stays **auth-only** (no org header) — installations are global per account.

## Related

- [create-organization.md](../organizations/create-organization.md) — org-scoped routes
- [health-check.md](../runtime/health-check.md) — public tier example
