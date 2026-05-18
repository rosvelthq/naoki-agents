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
| `ErrAuthRequired` | `401` |
| `ErrTokenRequired` | `400` |
| `ErrNotFound` | `404` |
| `ErrAlreadyUsed`, `ErrAlreadyMember` | `409` |
| `ErrEmailMismatch`, `ErrAccountDisabled` | `403` |
| `ErrExpired` | `410 Gone` |
| other | `500` |

## Use case (`acceptinvite.UseCase.Execute`)

1. Reject empty token → `ErrTokenRequired`; empty account → `ErrAuthRequired`.
2. `tokens.GetByToken` — nil → `ErrNotFound`; `Used` → `ErrAlreadyUsed`; past `ExpiresAt` → `ErrExpired`.
3. Case-insensitive email match (`strings.EqualFold`) — mismatch → `ErrEmailMismatch`.
4. `orgs.GetMember` for invite's org:
   - `ACTIVE` → `ErrAlreadyMember`
   - `DISABLED` → `ErrAccountDisabled`
   - `INVITED` → continue (upgrade path, skip `AddMember`)
5. Transaction:
   - `tokens.MarkUsed(token, accountID)` — false → `ErrAlreadyUsed` (race)
   - If no existing row: `orgs.AddMember(accountID, orgID)`
   - `orgs.UpdateMember` with `RoleID` from token, `Status: "ACTIVE"`
6. Commit → return `OrganizationID`.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `InviteTokenRepository.GetByToken` | invite token PostgreSQL repo | load invite |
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
- Use case: `core/application/usecases/organizations/members/accept_invite/use_case.go`
- Errors: `…/accept_invite/errors.go`
