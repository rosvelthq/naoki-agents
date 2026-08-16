# GET /v1/billing/subscription

Organization owner only. Local subscription snapshot without Stripe customer or subscription IDs.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requireOwner` → `billingH.GetSubscription`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`GetSubscription`)

1. Resolve org-scoped `getsubscription.UseCase`.
2. Load `bil_subscriptions` for the org.
3. Return plan code, interval, status, seats, period, `cancel_at_period_end`.

## Effects

Read-only.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "plan_code", "interval", "status", "seats", "current_period_start", "current_period_end", "cancel_at_period_end" }` |
| `401` | auth failure |
| `403` | not owner |
| `404` | billing disabled |

## Code index

- Route: `routes.go` (`RequireOwner(GetSubscription)`)
- Handler: `handlers/billing/subscription.go`
- Use case: `usecases/billing/resources/subscriptions/get/`
