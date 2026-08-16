# GET /v1/billing/plans

Auth-only catalog of public active packages. Remote product and price IDs are omitted. Registered only when `INTERNAL__BILLING__ENABLED=true`.

## HTTP chain

`Recovery` → `authMw` → `billingH.ListPlans`

Not applied: `orgMw`, `requireOwner`.

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization: Bearer …` |
| Body | none |

## Handler (`ListPlans`)

1. Nil use case → `404`.
2. `listplans.Execute`.
3. Map packages through `toPlanDTO` (no `product_rid` / `price_rid`) → `200` `{ "plans": […] }`.

## Effects

Read-only.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "plans": [{ "code", "interval", "billing_mode", "name", "description", "unit_amount_cents", "currency", "limits" }] }` |
| `401` | auth failure |
| `404` | billing disabled |

## Code index

- Route: `routes.go` (`protected.HandleFunc`, `GET /v1/billing/plans`)
- Handler: `handlers/billing/plans.go`
- Use case: `usecases/billing/resources/plans/list/`
