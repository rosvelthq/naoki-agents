# Job SEND_EMAIL

Delivers a single transactional email for an organization invite. Payload carries SMTP fields; no multi-phase pipeline.

## Entry

`orc_jobs.kind = 'SEND_EMAIL'`. One worker goroutine when SMTP is configured.

**Who enqueues**

| Trigger | Use case |
|---------|----------|
| `POST /v1/organizations/{orgId}/members/invite` | `organizations/members/invite.UseCase.Execute` |

Flow runs **after** invite token is committed to DB. Email is best-effort: inviter can share `InviteURL` manually if the job fails.

Enqueue details (`invite/use_case.go`):

- `job.MarshalEmailPayload` — `to`, `from`, `subject`, `html`, `text`
- Idempotency: `email:invite:{token}`
- `MaxAttempts = 1` (no crash-class retries for SMTP blips beyond queue default)

HTTP doc: [invite-organization-member.md](../organizations/invite-organization-member.md).

## Pool lifecycle

Adapter: `adapters/workers/emailsender.Handler`.

1. `job.UnmarshalEmailPayload` — failure → `Complete(UNWORKABLE, "bad payload: …")`
2. `EmailSender.Send(ctx, EmailMessage)` — failure → `Complete(FAILED, "SMTP send …")`
3. Success → `Complete(SUCCEEDED, "sent to …")`

No `IsHandleable`, no `Fail` path from handler (SMTP errors are tool-class Failed, not crash-class).

## Handle

Single step: map payload → `output.EmailMessage` → `adapters/emailsender/smtp` (or configured sender port).

## Bootstrap registration

`bootstrap.go`:

- SMTP from env → `emailSender` adapter
- If non-nil: `pool.Register(emailsender.New(emailSender), 1)`
- `inviteorgmember.NewUseCase(..., jobQueue, txMgr, callbackURL)` receives same queue

Independent of `NAOKI_JOBS_ENABLED` and container runtime.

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
| Payload | `source/service/core/domain/job/email_payload.go` |
| Invite enqueue | `source/service/core/application/usecases/organizations/members/invite/use_case.go` |
| SMTP adapter | `source/service/adapters/emailsender/smtp/` |
| Bootstrap | `bootstrap.go` (~895–898, invite wiring ~743+) |
| Pool | `source/service/adapters/workers/pool.go` |
