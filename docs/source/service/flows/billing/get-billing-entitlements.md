# GET /v1/billing/entitlements

Any organization member. Returns the effective package, subscription status, and per-feature limit plus current usage. Remote customer and subscription IDs are omitted.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `billingH.GetEntitlements`

Not applied: `requireOwner`.

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`GetEntitlements`)

1. Resolve org-scoped `getentitlement.UseCase`.
2. `Execute` → `EntitlementsService.Snapshot`.
3. Serialize `values` for all six features. `threads_per_ticket.current` is always `null`.

## Effects

Read-only. When `INTERNAL__BILLING__ENABLED=false` the route is unregistered (`404`).

## Response

| Status | Body |
|--------|------|
| `200` | `{ "package": { "code", "interval", "name" }, "status", "values": { "<feature>": { "limit", "current" } } }` |
| `401` | auth failure |
| `400` | missing `X-Organization-Id` |
| `403` / `404` | not a member |

## Code index

- Route: `routes.go` (`orgProtected`, `GET /v1/billing/entitlements`)
- Handler: `handlers/billing/entitlements.go`
- Use case: `usecases/billing/resources/entitlements/get/`
- Service: `services/billing/entitlements/`
