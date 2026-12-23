# Job BILLING_SEAT_SYNC

Updates Stripe subscription quantity after organization membership changes. Does not run inside the HTTP request that accepted or removed a member.

## Entry

`orc_jobs.kind = 'BILLING_SEAT_SYNC'`. One worker when `INTERNAL__BILLING__ENABLED=true`.

**Who enqueues**

| Trigger | Use case |
|---------|----------|
| `POST /v1/invites/{token}/accept` | after membership write, before commit |
| `DELETE /v1/organizations/members/{accountId}` | after membership write, before commit |

Enqueue is a no-op unless billing is enabled, the effective package is `per_seat`, and `subscription_rid` is set. Invite create, role change, list, and reject do not enqueue. Enqueue failure rolls back the membership write.

Keys: `JobRequest` returns `billing:seatsync`; `JobDispatchService` prefixes `org:<organizationID>:`. Max concurrency per org: one.

## Pool lifecycle

Adapter: `adapters/workers/billingseatsync.Handler`.

1. Decode `BillingSeatSyncPayload`.
2. `apply_seatsync.Execute` → `SubscriptionsService.SyncSeats`.
3. Provider errors are `output.ErrInfrastructure` (crash-class retry). Other errors are tool-class `FAILED`.

`SyncSeats` counts active members (min 1), skips Stripe when quantity already matches, otherwise `UpdateSubscriptionQuantity` then `UpdateSeats` (**seats only** — it does not write `synced_at`). Provider failure leaves local seats unchanged. The follow-up `customer.subscription.updated` remains eligible to apply plan/status/period.

## Bootstrap

`wire/workers.go`: register only when billing is enabled.

Independent of `INTERNAL__JOBS__ENABLED`.

## Effects

| Target | Change |
|--------|--------|
| Stripe | subscription item quantity |
| `bil_subscriptions.seats` | after provider success |
| `orc_jobs` | terminal FINISHED or crash-class retry |

## Code index

| Area | Path |
|------|------|
| Handler | `adapters/workers/billingseatsync/` |
| Use case | `usecases/billing/capabilities/seatsync/apply/` |
| Enqueue | `library/jobenqueue/billingseatsync/` |
| Service | `services/billing/subscriptions/svc_sync_seats.go` |
| Accept/remove hooks | `invites/accept`, `members/remove` |
