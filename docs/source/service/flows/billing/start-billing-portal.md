# POST /v1/billing/portal

Organization owner opens the Stripe Customer Portal. Registered only when `INTERNAL__BILLING__ENABLED=true`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requireOwner` → `billingH.StartPortal`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Use case

1. Load local subscription.
2. Missing `customer_rid` → `409` (`billing customer is not provisioned`).
3. Create Portal Session with `INTERNAL__BILLING__PORTAL_RETURN_URL`.

## Effects

None locally. Plan/status changes arrive via [receive-stripe-webhook](receive-stripe-webhook.md).

## Response

| Status | Body |
|--------|------|
| `200` | `{ "portal_url" }` |
| `403` | not owner |
| `409` | no Stripe customer |
| `503` | Stripe unavailable |

## Code index

- Handler: `handlers/billing/portal.go`
- Use case: `usecases/billing/capabilities/portal/start/`
