# POST /v1/webhooks/stripe

Public Stripe webhook. Authenticates via `Stripe-Signature`. Organization ID comes only from signed metadata. Registered only when `INTERNAL__BILLING__ENABLED=true`.

## HTTP chain

Registered on **root** `mux` — no Bearer, no `X-Organization-Id`.

## Request

| Part | Detail |
|------|--------|
| Headers | `Stripe-Signature` (required) |
| Body | Raw Stripe event JSON, capped at 64 KiB |

Missing/invalid signature → `401` generic, zero writes. Malformed supported payload → `400` generic. JWT does not substitute the signature.

## Handler (`Stripe`)

1. `webhook.ConstructEvent` with `EXTERNALS__STRIPE__WEBHOOK_SECRET`.
2. Dispatch:

| Event | Use case |
|-------|----------|
| `checkout.session.completed` | `checkout_webhook` — bind remote ids, retrieve subscription from Stripe, apply plan/status/seats/period |
| `customer.subscription.created` / `.updated` / `.deleted` | `subscription_webhook` — apply plan, status, seats, period |
| other | `200`, no persist |

Subscription events require exactly one item plus `price.id`, quantity, timestamps, status, and `metadata.organization_id`.

3. Duplicate `event_rid` → `200` without reapplying (monotonic `synced_at`).
4. Permanent domain errors (customer/subscription conflict, invalid sync state) → `400`.
5. Transient errors (including unknown `price_rid` / plan not found) → `500` so Stripe retries after the catalog is fixed.
6. Success → `200` `{ "status": "accepted" }`.

Deleted subscription: local row returns to Free, status `CANCELED`, `subscription_rid` cleared, `customer_rid` kept, seats = active members (min 1).

## Effects

- `bil_webhook_events` claim row (id, type, timestamp only — no body).
- `bil_subscriptions` update when claimed.

## Code index

- Handler: `handlers/billing/stripe_webhook.go`
- Use cases: `usecases/billing/capabilities/webhooks/checkout/`, `…/subscription/`
- Service: `services/billing/subscriptions/` (`ApplyCheckoutState`, `ApplyProviderState`)
