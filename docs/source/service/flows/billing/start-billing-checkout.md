# POST /v1/billing/checkout

Organization owner starts Stripe Checkout for a public paid plan. Registered only when `INTERNAL__BILLING__ENABLED=true`.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requireOwner` → `billingH.StartCheckout`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | `{ "plan_code": "pro", "interval": "month" }` |

## Handler (`StartCheckout`)

1. Decode body.
2. Org-scoped `startcheckout.Execute`.
3. `200` `{ "checkout_url": "…" }`.

## Use case

1. Reject empty/invalid plan or interval; reject Free, private, inactive, or missing `price_rid`.
2. Reject if a paid-effective Stripe `subscription_rid` already exists (`409`, manage in Portal).
3. Ensure Stripe Customer (idempotency `billing:customer:<orgID>`) and persist `customer_rid` **before** creating the Session.
4. Quantity `1` for flat; active member count (min 1) for per-seat.
5. Create Checkout Session (idempotency `billing:checkout:<orgID>:<priceRID>:<quantity>`).

Provider 429/5xx/timeout → `output.ErrInfrastructure` → HTTP `503`.

## Effects

- May write `bil_subscriptions.customer_rid`.
- No local plan change until [receive-stripe-webhook](receive-stripe-webhook.md).

## Response

| Status | Body |
|--------|------|
| `200` | `{ "checkout_url" }` |
| `400` | invalid plan or URL |
| `403` | not owner |
| `409` | already subscribed |
| `503` | Stripe unavailable |

## Code index

- Handler: `handlers/billing/checkout.go`
- Use case: `usecases/billing/capabilities/checkout/start/`
- Provider: `adapters/billingprovider/stripe/` (or `mock` / `noop`)
