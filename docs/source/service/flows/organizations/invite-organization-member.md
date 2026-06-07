# POST /v1/organizations/members/invite

Creates an invite token for an email address and returns a shareable link. The recipient accepts via [accept-organization-invite.md](./accept-organization-invite.md). Optionally enqueues a [SEND_EMAIL](../jobs/send-invite-email.md) job when SMTP is configured.

## HTTP chain

`Recovery` → `authMw` → `orgMw` → `requirePerm("members", "invite")` → `Handler.InviteMember`

## Request

| Part | Value |
|------|--------|
| Headers | `Authorization`, `X-Organization-Id` |
| Body JSON | `email` (required), `roleName` (optional — defaults to `"member"`) |

## Handler (`InviteMember`)

1. Org ID from context.
2. Decode `InviteMemberRequest`.
3. `createInvite.Execute` with `{OrganizationID, Email, RoleName}`.
4. Command validation (`orgcommand.*`, wrapped) and domain errors → `400` / other statuses via `usecasehttperr.WriteUseCaseError`.
5. Other errors → log + `500`.
6. Success → `201` + `{ "inviteToken", "inviteUrl" }`.

## Use case (`createinvite.UseCase.Execute`)

1. Validate `OrganizationID` and `Email` (`orgcommand.ErrOrganizationIDRequired`, `orgcommand.ErrEmailRequired`).
2. Resolve role: `orgRls.GetRoleByName(roleName)` or default `"member"`; unknown role → `orgcommand.ErrUnknownRole`; missing seeded member role → `orgcommand.ErrMemberRoleNotFound`.
3. Generate 32 random bytes → hex token; build `invite.InviteToken` (7-day expiry, `Used: false`).
4. Transaction: `tokens.Create` → `INSERT INTO invite_tokens`; commit.
5. Build `inviteURL = callbackURL + token` (`ORGANIZATION_INVITATION_CALLBACK`, default `http://localhost:5173/invites?token=`).
6. **Email (conditional):** if `dispatch != nil` (wired when `SMTP_HOST` is set in bootstrap):
   - `dispatch.Enqueue(ctx, sendemail.JobRequest{From: cfg.SMTP.OutboundNotifyFrom, …, JobConfiguration: {CustomIdempotencyKey: "email:invite:"+token}})` — see [send-invite-email.md](../jobs/send-invite-email.md).
7. Return token + URL even when dispatch is nil (inviter can share link manually).

Token persistence happens **before** enqueue; email is best-effort after commit.

## Adapters

| Port method | Implementation | Purpose |
|-------------|----------------|---------|
| `OrgRoleRepository.GetRoleByName` | `orgrolerepository/postgresql/get_role_by_name.go` | resolve `role_id` |
| `InviteTokenRepository.Create` | `invitetokenrepository/postgresql/create.go` | persist invite |
| `JobDispatchService.Enqueue` | `services/jobdispatch` → `jobqueue/postgresql` (when SMTP configured) | `SEND_EMAIL` job row |
| `TxManager.Begin` | bootstrap | token insert transaction |

Bootstrap: `inviteQueue` is set to `jobQueueAll` only when `emailSender != nil` (`SMTP_HOST` non-empty).

## Effects

- Row in `invite_tokens`.
- Optional row in `orc_jobs` (kind `SEND_EMAIL`) — worker delivers via SMTP.
- No org membership row until accept. Authenticated preview: [preview-organization-invitation.md](./preview-organization-invitation.md). Pending invites are listed via [list-organization-invitations.md](./list-organization-invitations.md).

## Response

| Status | Body |
|--------|------|
| `201` | `{ "inviteToken", "inviteUrl" }` |
| `400` | validation (missing email, unknown role) |
| `403` | forbidden |
| `500` | token/DB/enqueue failure |

## Code index

- Handler: `handlers/organizations/invite_member.go`
- HTTP error mapping: `internal/usecasehttperr/errors.go`
- Use case: `core/application/usecases/organizations/resources/invites/create/create_invite_execute.go`
- Job kind: `core/domain/job/kind.go` (`KindSendEmail`)
- Bootstrap: `bootstrap.go` lines ~718–735 (`inviteQueue`, `OrganizationInvitationCallback`)
