# Job SEND_EMAIL

Delivers a single transactional email for an organization invite. Payload carries SMTP fields; no multi-phase pipeline.

## Entry

`orc_jobs.kind = 'SEND_EMAIL'`. One worker goroutine when SMTP is configured.

**Who enqueues**

| Trigger | Use case |
|---------|----------|
| `POST /v1/organizations/members/invite` | `organizations/resources/invites/create.UseCase.Execute` |

Flow runs **after** invite token is committed to DB. Email is best-effort: inviter can share `InviteURL` manually if the job fails.

Enqueue details (`source/service/core/application/usecases/organizations/resources/invites/create/create_invite_execute.go`):

- `job.MarshalEmailPayload` — `to`, `from`, `subject`, `html`, `text`
- Idempotency: `email:invite:{token}`
- `MaxAttempts = 1` (no crash-class retries for SMTP blips beyond queue default)

HTTP doc: [invite-organization-member.md](../organizations/invite-organization-member.md).

## Pool lifecycle

Adapter: `adapters/workers/emailsender.Handler` (thin driving adapter).

1. `job.UnmarshalEmailPayload` — failure → `Complete(UNWORKABLE, "bad payload: …")`
2. `outbound/sendemail.UseCase.Execute` — maps payload → `EmailSender.Send`
3. Use case outcome → `Complete(SUCCEEDED | FAILED | UNWORKABLE, note)`

No `IsHandleable`, no crash-class `Fail` path (SMTP errors are tool-class Failed, not queue retry).

## Handle

Single step: decode payload in handler → `sendemail.Execute` → `output.EmailMessage` → `adapters/emailsender/smtp` (or configured sender port).

## Bootstrap registration

`wire/workers.go`:

- SMTP from env → `emailSender` adapter
- If non-nil: `sendemail.NewUseCase(emailSender)` + `pool.Register(emailsender.New(uc), 1)`
- `inviteorgmember.NewUseCase(..., jobQueue, txMgr, callbackURL)` receives same queue

Independent of `INTERNAL__JOBS__ENABLED` and container runtime.

## Effects

| Target | Change |
|--------|--------|
| External SMTP | one message |
| `orc_jobs` | terminal FINISHED + log note |

No domain tables updated by the worker itself.

## Code index

| Area | Path |
|------|------|
| Handler | `source/service/adapters/workers/emailsender/handler.go` |
| Use case | `source/service/core/application/usecases/outbound/sendemail/` |
| Payload | `source/service/core/domain/job/email_payload.go` |
| Invite enqueue | `source/service/core/application/usecases/organizations/resources/invites/create/create_invite_execute.go` |
| SMTP adapter | `source/service/adapters/emailsender/smtp/` |
| Bootstrap | `wire/workers.go` |
| Pool | `source/service/adapters/workers/pool.go` |
