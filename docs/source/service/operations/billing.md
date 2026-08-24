# Billing operations

Operational runbook for catalog, Stripe subscriptions, webhooks, seat sync, and quota enforcement. LLM token/cost metering and append-only calculation provenance exist; consumable credit ledgers, holds, and Stripe usage submission do not.

## 1. Required variables

Validate configuration without printing secrets. Confirm presence and length only:

```bash
for k in \
  INTERNAL__BILLING__ENABLED \
  INTERNAL__BILLING__DEFAULT_PLAN_CODE \
  EXTERNALS__STRIPE__SECRET_KEY \
  EXTERNALS__STRIPE__WEBHOOK_SECRET \
  INTERNAL__BILLING__CHECKOUT_SUCCESS_URL \
  INTERNAL__BILLING__CHECKOUT_CANCEL_URL \
  INTERNAL__BILLING__PORTAL_RETURN_URL
do
  v="${(P)k}"
  printf '%s set=%s len=%s\n' "$k" "$([[ -n $v ]] && echo yes || echo no)" "${#v}"
done
```

`INTERNAL__BILLING__ENABLED=false` (default) skips Stripe URL/key validation. When true, secret key, webhook secret, and the three absolute URLs are required. Value `sk_test_naoki_mock` selects the in-process mock adapter, not live Stripe. Never log or echo secret values.

Full names: [configuration.md](../presentation/service/configuration.md).

## 2. Products and prices

The migration creates **schema plus the default Free row only**. Paid packages are not seeded. Insert them per environment after you create Stripe Products and Prices.

1. Create one Product per paid package in the Stripe Dashboard (or API).
2. Create a Price per interval (`month`, `year`) on that Product.
3. Insert the matching `bil_plans` row (`code`, `interval`, limits, amounts) and set `price_rid`. Leave Free without a price.
4. Do not commit live Stripe IDs. Local e2e inserts a `pro`/`month` fixture with `price_mock_pro`.

Checkout rejects Free, private, inactive, and plans with an empty `price_rid`.

## 3. Webhook endpoint and events

Endpoint: `POST /v1/webhooks/stripe`. Public; `Stripe-Signature` required; no JWT.

Create the Stripe WebhookEndpoint with `api_version` matching the app’s `stripe-go` pin (currently `2025-03-31.basil`). If the endpoint uses the account default (e.g. `2026-02-25.clover`), `ConstructEvent` rejects every delivery; the handler also sets `IgnoreAPIVersionMismatch` as a safety net.

Never store `EXTERNALS__STRIPE__WEBHOOK_SECRET` with a trailing newline — Secrets Manager + CLI `echo` often add one and every Stripe delivery then returns 401.

Enable exactly these four events:

- `checkout.session.completed`
- `customer.subscription.created`
- `customer.subscription.updated`
- `customer.subscription.deleted`

Body cap is 64 KiB. Organization ID is taken only from signed metadata.

## 4. Rotate the webhook secret

1. Create a new signing secret in the Stripe Dashboard.
2. Deploy `EXTERNALS__STRIPE__WEBHOOK_SECRET` with the new value.
3. Confirm a test event returns 200.
4. Delete the old secret in Stripe.

Rotating this secret does not rotate Checkout keys or other GitHub secrets.

## 5. Look up a webhook event

```sql
SELECT event_rid, type, provider_created_at, processed_at
FROM bil_webhook_events
WHERE event_rid = '<evt_...>';
```

No payload or PII is stored on this table. Duplicate `event_rid` is claimed once; retries return 200 without reapplying.

## 6. Look up a subscription

```sql
SELECT organization_id, status, seats, plan_id, cancel_at_period_end,
       current_period_start, current_period_end, synced_at
FROM bil_subscriptions
WHERE organization_id = '<uuid>';
```

Do not select `customer_rid` or `subscription_rid` in shared logs. HTTP `GET /v1/billing/subscription` already omits remote IDs.

## 7. Retry an event from Stripe

Use Dashboard → Developers → Events → Resend. The handler is idempotent on `event_rid`. Out-of-order subscription updates are ignored when the stored `synced_at` is newer than the event.

### Paid but org still shows Free

Checkout binds remote ids and applies the paid package from a live Stripe subscription retrieve (same event). Subscription webhooks remain the ongoing sync path via `bil_plans.price_rid`.

1. Confirm catalog prices match Stripe live Price IDs:

```sql
SELECT code, interval, price_rid, active FROM bil_plans ORDER BY sort;
```

2. Orgs stuck after payment (bound Stripe ids, still Free plan):

```sql
SELECT s.organization_id, p.code, s.status, s.subscription_rid, s.customer_rid, s.synced_at
FROM bil_subscriptions s
JOIN bil_plans p ON p.id = s.plan_id
WHERE s.subscription_rid IS NOT NULL AND p.code = 'free';
```

3. If `price_rid` is wrong/null for starter/pro, `UPDATE bil_plans SET price_rid = 'price_…' WHERE code = '…' AND interval = 'month'`, then Resend the failed `customer.subscription.*` events in Stripe (or wait for 500 retries after deploy).

4. Webhook failures: Dashboard → Developers → Webhooks → failed deliveries for `/v1/webhooks/stripe`.

## 8. Enqueue `BILLING_SEAT_SYNC`

There is no jobsgen kind for seat sync. The existing path is membership mutation on a **per-seat** org with `subscription_rid` set:

- accept invite (`POST /v1/invites/{token}/accept`)
- remove member (`DELETE /v1/organizations/members/{accountId}`)

Both call `SubscriptionsService.QueueSeatSync` after the membership write, before commit. Idempotency key: `org:<organizationID>:billing:seatsync`. Seat sync updates `seats` only and does **not** write `synced_at`. See [sync-billing-seats.md](../flows/jobs/sync-billing-seats.md).

## 9. Duplicate or out-of-order events

| Symptom | Meaning |
|---------|---------|
| 200, no local change, `bil_webhook_events` already has `event_rid` | Duplicate; claim lost |
| 200, subscription unchanged | Event `created` older than `synced_at` |
| 401 | Missing/invalid `Stripe-Signature` (JWT is not a substitute) |
| 400 | Permanent domain error (conflict, invalid payload); Stripe will not retry |
| 500 | Transient (incl. unknown `price_rid`); Stripe retries |

## 10. Rollback

Set `INTERNAL__BILLING__ENABLED=false` and restart.

- `/v1/billing/*` and the Stripe webhook are unregistered.
- Quota enforcement becomes unlimited and does not run `COUNT`.
- `bil_*` rows are **not** deleted.

## 11. Manual row edits

Do **not** edit `synced_at`, `seats`, or `status` on `bil_subscriptions` except during an approved, audited incident. Prefer Stripe replay or a new Checkout/Portal session.

## 12. Credits

This version does not implement a consumable credit balance, `bil_credit_*` ledger, holds, or Stripe usage submission. LLM usage metering is persisted separately under `orc_llm_usage_*`; `unpriced` messages must be reconciled before those totals are used for billing.

Raw usage rows stay immutable. Successor calculations are append-only (`created_at`, then `id`); “current” is the latest append, not greatest `priced_at`. Model revisions are selected only by their `[published_at, retired_at)` interval. Equivalent overlapping catalog revisions are an administrative conflict, never an implicit “latest row wins.”

## 13. Over-quota freeze

Naoki never deletes resources on downgrade. When `current > limit` on any org-level finite feature (seats, projects, repositories, tickets, mcp_servers), work is frozen until the org deletes down to the cap or pays for a package that covers usage:

- Creates already return HTTP 402 `plan_limit_reached`.
- `JobDispatch` rejects work kinds with the same error (ticket transition into `TODO` maps to 402). At cap (`current == limit`) enqueue still succeeds.
- Interactive LLM send (session, agentic, chat) returns 402. Reads and deletes stay allowed.
- Exempt kinds so the org can prune or pay: `SEND_EMAIL`, `BILLING_SEAT_SYNC`, `ENVIRONMENT_TEARDOWN`.
- `threads_per_ticket` is per-ticket and is not part of this org freeze.
- `INTERNAL__BILLING__ENABLED=false` skips the freeze.
