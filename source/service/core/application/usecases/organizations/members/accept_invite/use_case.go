package acceptinvite

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs   output.OrganizationRepository
	tokens output.InviteTokenRepository
}

func NewUseCase(
	orgs output.OrganizationRepository,
	tokens output.InviteTokenRepository,
) *UseCase {
	return &UseCase{orgs: orgs, tokens: tokens}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Token == "" {
		return Response{}, fmt.Errorf("token is required")
	}
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("must be authenticated")
	}

	it, err := uc.tokens.GetByToken(ctx, cmd.Token)
	if err != nil {
		return Response{}, fmt.Errorf("get invite token: %w", err)
	}
	if it == nil {
		return Response{}, fmt.Errorf("invite not found")
	}
	if it.Used {
		return Response{}, fmt.Errorf("invite already used")
	}
	if time.Now().After(it.ExpiresAt) {
		return Response{}, fmt.Errorf("invite has expired")
	}

	// Add member to organization
	if err := uc.orgs.AddMember(ctx, cmd.AccountID, it.OrganizationID); err != nil {
		return Response{}, fmt.Errorf("add member: %w", err)
	}

	// Set role from the invite
	roleID := it.RoleID
	member := organization.Member{
		AccountID:      cmd.AccountID,
		OrganizationID: it.OrganizationID,
		RoleID:         &roleID,
		Status:         "ACTIVE",
	}
	if err := uc.orgs.UpdateMember(ctx, member); err != nil {
		return Response{}, fmt.Errorf("update member role: %w", err)
	}

	// Mark token as used
	if err := uc.tokens.MarkUsed(ctx, cmd.Token, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("mark token used: %w", err)
	}

	return Response{OrganizationID: it.OrganizationID}, nil
}
