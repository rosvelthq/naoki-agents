# GET /v1/invites/{token}/preview

Authenticated preview for the invite accept UI. Created invites come from [invite-organization-member.md](./invite-organization-member.md); acceptance is [accept-organization-invite.md](./accept-organization-invite.md).

## HTTP chain

`authMw` → `Handler.PreviewInvitation` (root mux, no `orgMw`).

## Security

- **Bearer required** — unauthenticated callers receive `401`.
- **Email match** via `organizationinvite.Service.LoadPendingForAccount` — mismatch returns **`invite.ErrNotFound` → `404`** (same as unknown token; no enumeration).
- Path `token` identifies the row; it is not a substitute for authentication.

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization: Bearer …` |
| Path | `token` |
| Body | none |

## Handler

1. Account from context → else `401`.
2. `previewinvite.Execute` with token + account id/email.
3. Shared invite error mapping; infra → `500`.
4. `200` + `{ organizationName, email, expiresAt }`.

| Condition | Status |
|-----------|--------|
| missing account | `401` |
| `invite.ErrAuthRequired` | `401` |
| `invitecommand.ErrTokenRequired` | `400` |
| `invite.ErrNotFound` (unknown token, wrong email, missing org) | `404` |
| `invite.ErrAlreadyUsed` | `409` |
| `invite.ErrExpired` | `410` |
| other | `500` |

## Use case (`previewinvite.UseCase.Execute`)

1. `ErrAuthRequired` if no account id.
2. `OrganizationInvite.LoadPendingForAccount` — pending + email match.
3. `orgs.GetByID` — nil → `ErrNotFound`.

## Service (`organizationinvite.Service`)

`LoadPendingForAccount(ctx, token, accountEmail)` — shared with accept; see [accept-organization-invite.md](./accept-organization-invite.md).

## Code index

- Handler: `handlers/organizations/preview_invitation.go`
- Use case: `source/service/core/application/usecases/organizations/resources/invites/preview/` (`preview_invite_usecase.go`, `preview_invite_execute.go`)
- Service: `core/application/services/organizationinvite/`
