# DELETE /v1/organizations/members/invites/{inviteId}

Cancels a pending email invitation for the organization in `X-Organization-Id`. Only unused, unexpired invites can be cancelled. Listed via [list-organization-invitations.md](./list-organization-invitations.md); created via [invite-organization-member.md](./invite-organization-member.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("members", "invite")` → `Handler.CancelInvitation`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Path | `inviteId` (UUID from list invitations) |
| Body | none |

## Handler (`CancelInvitation`)

1. Org ID + path `inviteId`.
2. `cancelInvite.Execute`.
3. `invite.ErrNotFound` → `404`; `orgcommand.ErrOrganizationIDRequired` / `invitecommand.ErrInviteIDRequired` → `400`; other → `500`; success → `204 No Content`.

## Use case (`cancelinvite.UseCase.Execute`)

1. Empty org → `orgcommand.ErrOrganizationIDRequired`; empty invite id → `invitecommand.ErrInviteIDRequired`.
2. `tokens.DeletePendingByID(ctx, organizationID, inviteID)` — single `DELETE` scoped to org, pending rows only (`used = false`, `expires_at > now()`).

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `InviteTokenRepository.DeletePendingByID` | `invitetokenrepository/postgresql/delete_pending_by_id.go` | delete pending row |

## Effects

- Row removed from `invite_tokens`.
- Accept link for that token stops working (token no longer exists).

## Response

| Status | Body |
|--------|------|
| `204` | empty |
| `404` | invitation not found (missing, used, or expired) |
| `400` | validation error |
| `403` | forbidden |
| `500` | infrastructure error |

## Code index

- Handler: `handlers/organizations/cancel_invitation.go`
- Use case: `source/service/core/application/usecases/organizations/resources/invites/cancel/` (`cancel_invite_usecase.go`, `cancel_invite_execute.go`)
