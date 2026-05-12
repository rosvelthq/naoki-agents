package inviteorgmember

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs    output.OrganizationRepository
	orgRls  output.OrgRoleRepository
	tokens  output.InviteTokenRepository
	mailer  output.EmailSender
}

func NewUseCase(
	orgs output.OrganizationRepository,
	orgRls output.OrgRoleRepository,
	tokens output.InviteTokenRepository,
	mailer output.EmailSender,
) *UseCase {
	return &UseCase{orgs: orgs, orgRls: orgRls, tokens: tokens, mailer: mailer}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("organization id is required")
	}
	if cmd.Email == "" {
		return Response{}, fmt.Errorf("email is required")
	}

	// Validate the role exists
	if cmd.RoleID != "" {
		role, err := uc.orgRls.GetRoleByName(ctx, cmd.RoleID)
		if err != nil {
			return Response{}, fmt.Errorf("get role: %w", err)
		}
		if role == nil {
			return Response{}, fmt.Errorf("unknown role: %s", cmd.RoleID)
		}
		cmd.RoleID = role.ID
	} else {
		memberRole, err := uc.orgRls.GetRoleByName(ctx, "member")
		if err != nil {
			return Response{}, fmt.Errorf("get member role: %w", err)
		}
		if memberRole == nil {
			return Response{}, fmt.Errorf("member role not found")
		}
		cmd.RoleID = memberRole.ID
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
		RoleID:         cmd.RoleID,
		ExpiresAt:      time.Now().Add(7 * 24 * time.Hour),
		Used:           false,
	}
	if err := uc.tokens.Create(ctx, it); err != nil {
		return Response{}, fmt.Errorf("create invite token: %w", err)
	}

	inviteURL := "/v1/invites/" + token + "/accept"

	// Send email when a mailer is configured; graceful no-op otherwise.
	if uc.mailer != nil {
		if err := uc.mailer.Send(ctx, output.EmailMessage{
			To:      cmd.Email,
			From:    "demo-32dd57da900e2dfe@example.com",
			Subject: "You've been invited to a Naoki organization",
			HTML:    inviteHTML(inviteURL),
			Text:    fmt.Sprintf("Accept your invitation: %s", inviteURL),
		}); err != nil {
			return Response{}, fmt.Errorf("send invite email: %w", err)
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
