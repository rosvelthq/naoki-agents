# GET /v1/organizations/members/invites

Lists pending (unused, unexpired) email invitations for the organization in `X-Organization-Id`. Invites are created via [invite-organization-member.md](./invite-organization-member.md) and removed from this list when accepted via [accept-organization-invite.md](./accept-organization-invite.md), when they expire, or when cancelled via [cancel-organization-invitation.md](./cancel-organization-invitation.md).

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("members", "read")` → `Handler.ListInvitations`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body | none |

## Handler (`ListInvitations`)

1. Org ID from context.
2. `listInvites.Execute` with `listinvites.Command{OrganizationID}`.
3. `orgcommand.ErrOrganizationIDRequired` → `400`; other errors → `500`.
4. Map each `invite.InviteToken` → `InvitationDTO`; `200` + `{ "invitations": [...] }`.

## Use case (`listinvites.UseCase.Execute`)

1. Empty `OrganizationID` → `orgcommand.ErrOrganizationIDRequired`.
2. `tokens.ListPendingByOrganization(ctx, organizationID)` → slice of pending invite tokens.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `InviteTokenRepository.ListPendingByOrganization` | `invitetokenrepository/postgresql/list_pending_by_org.go` | single query on `invite_tokens` (`used = false`, `expires_at > now()`) |

## Effects

Read-only. No N+1 — one SQL query returns all pending rows for the org.

## Response

| Status | Body |
|--------|------|
| `200` | `{ "invitations": [{ "id", "email", "roleId?", "invitedAt", "expiresAt?" }] }` |
| `400` | validation error |
| `403` | forbidden |
| `500` | infrastructure error |

## Code index

- Handler: `handlers/organizations/list_invitations.go`
- Use case: `source/service/core/application/usecases/organizations/resources/invites/list/` (`list_invites_usecase.go`, `list_invites_execute.go`)
