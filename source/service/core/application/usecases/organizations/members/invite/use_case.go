package inviteorgmember

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs        output.OrganizationRepository
	orgRls      output.OrgRoleRepository
	tokens      output.InviteTokenRepository
	queue       output.JobQueue
	txMgr       output.TxManager
	callbackURL string
}

func NewUseCase(
	orgs output.OrganizationRepository,
	orgRls output.OrgRoleRepository,
	tokens output.InviteTokenRepository,
	queue output.JobQueue,
	txMgr output.TxManager,
	callbackURL string,
) *UseCase {
	return &UseCase{orgs: orgs, orgRls: orgRls, tokens: tokens, queue: queue, txMgr: txMgr, callbackURL: callbackURL}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, &ValidationError{Message: "organization id is required"}
	}
	if cmd.Email == "" {
		return Response{}, &ValidationError{Message: "email is required"}
	}

	// Validate the role exists
	roleID := ""
	if cmd.RoleName != "" {
		role, err := uc.orgRls.GetRoleByName(ctx, cmd.RoleName)
		if err != nil {
			return Response{}, fmt.Errorf("get role: %w", err)
		}
		if role == nil {
			return Response{}, &ValidationError{Message: fmt.Sprintf("unknown role: %s", cmd.RoleName)}
		}
		roleID = role.ID
	} else {
		memberRole, err := uc.orgRls.GetRoleByName(ctx, "member")
		if err != nil {
			return Response{}, fmt.Errorf("get member role: %w", err)
		}
		if memberRole == nil {
			return Response{}, fmt.Errorf("member role not found")
		}
		roleID = memberRole.ID
	}

	// Generate a random token
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return Response{}, fmt.Errorf("generate token: %w", err)
	}
	token := hex.EncodeToString(b)

	it := invite.InviteToken{
		Token:          token,
		OrganizationID: cmd.OrganizationID,
		Email:          cmd.Email,
		RoleID:         roleID,
		ExpiresAt:      time.Now().Add(7 * 24 * time.Hour),
		Used:           false,
	}

	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := uc.tokens.Create(txCtx, it); err != nil {
		return Response{}, fmt.Errorf("create invite token: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	inviteURL := uc.callbackURL + token

	// Email is best-effort: the token is already persisted so the inviter
	// can share the link manually even when SMTP is down.
	if uc.queue != nil {
		payload := job.MarshalEmailPayload(job.EmailPayload{
			To:      cmd.Email,
			From:    "demo-32dd57da900e2dfe@example.com",
			Subject: "You've been invited to a Naoki organization",
			HTML:    inviteHTML(inviteURL),
			Text:    fmt.Sprintf("Accept your invitation: %s", inviteURL),
		})
		idem := "email:invite:" + token
		j, err := job.New(job.KindSendEmail, payload, idem)
		if err != nil {
			return Response{}, fmt.Errorf("new email job: %w", err)
		}
		j.MaxAttempts = 1
		if _, err := uc.queue.Enqueue(ctx, *j); err != nil {
			return Response{}, fmt.Errorf("enqueue email job: %w", err)
		}
	}

	return Response{
		InviteToken: token,
		InviteURL:   inviteURL,
	}, nil
}

func inviteHTML(link string) string {
	return fmt.Sprintf(`<p>You've been invited to join an organization on Naoki.</p>
<p><a href="%s">Accept invitation</a></p>
<p>This link expires in 7 days.</p>`, link)
}
