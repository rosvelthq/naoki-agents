# POST /v1/invites/{token}/accept

Authenticated user accepts an invite created by [invite-organization-member.md](./invite-organization-member.md). The org is embedded in the invite token — **no** `X-Organization-Id` header.

## HTTP chain

Registered on the **root** mux (not the `protected` subtree):

`authMw` → `Handler.AcceptInvite`

Not applied: `Recovery` (this route is not wrapped by `middleware.Recovery()`), `orgMw`, `requirePerm`.

`authMw` alone validates the bearer and injects account + email into context.

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization: Bearer …` |
| Path | `token` — invite token string from email/link |
| Body | none |

## Handler (`AcceptInvite`)

1. Require account in context; else `401`.
2. `token := r.PathValue("token")`.
3. `acceptInvite.Execute` with `{Token, AccountID, AccountEmail}`.
4. Map domain errors to HTTP status (see table below).
5. Success → `200` + `{ "organizationId": "<uuid>" }`.

| Error | Status |
|-------|--------|
| `invite.ErrAuthRequired` | `401` |
| `invitecommand.ErrTokenRequired` | `400` |
| `ErrNotFound` | `404` |
| `organization.ErrAlreadyMember` | `409` |
| `organization.ErrAccountDisabled` | `403` |
| `billing.ErrLimitReached` | `402` `{ "error": "plan limit reached", "code": "plan_limit_reached", "feature": "seats", "limit", "current" }` |
| `ErrExpired` | `410 Gone` |
| other | `500` |

## Use case (`acceptinvite.UseCase.Execute`)

1. Reject empty account → `ErrAuthRequired`.
2. `OrganizationInvite.LoadPendingForAccount` — token load, pending check, case-insensitive email match; unknown token **or email mismatch** → `ErrNotFound` (anti-enumeration).
3. `orgs.GetMember` for invite's org:
   - `ACTIVE` → `organization.ErrAlreadyMember`
   - `DISABLED` → `organization.ErrAccountDisabled`
   - `INVITED` → continue (upgrade path, skip `AddMember`)
4. `EntitlementsService.Check` with `FeatureSeats`, requested 1, for `it.OrganizationID` (hard: only `ACTIVE` members count). Limit reached → **402**, token stays pending.
5. Transaction:
   - `tokens.MarkUsed(token, accountID)` — false → `ErrAlreadyUsed` (race)
   - If no existing row: `orgs.AddMember(accountID, orgID)`
   - `orgs.UpdateMember` with `RoleID` from token, `Status: "ACTIVE"`
   - `SubscriptionsService.QueueSeatSync` after the membership is ACTIVE
6. Commit → return `OrganizationID`.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `organizationinvite.Service` | `services/organizationinvite/` | load + validate pending invite |
| `InviteTokenRepository.GetByToken` | invite token PostgreSQL repo | used by service |
| `InviteTokenRepository.MarkUsed` | same package | atomic claim |
| `OrganizationRepository.GetMember` | org member repo | idempotency / status checks |
| `OrganizationRepository.AddMember` | `add_member.go` | new membership |
| `OrganizationRepository.UpdateMember` | `update_member.go` | role + ACTIVE |
| `TxManager.Begin` | bootstrap | atomic accept |

## Effects

- `invite_tokens.used = true`, `accepted_by` set.
- `org_members` row created or updated to ACTIVE with invited role.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "organizationId" }` |
| `4xx` | see error table |
| `401` | missing bearer / account |

## Code index

- Route: `routes.go` (`mux.Handle` before `/v1/` protected mount)
- Handler: `handlers/organizations/accept_invite.go`
- Use case: `source/service/core/application/usecases/organizations/capabilities/invites/accept/` (`accept_invite_usecase.go`, `accept_invite_execute.go`)
- Service: `core/application/services/organizationinvite/`
