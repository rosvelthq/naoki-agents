package cancel

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	invitecommand "naokiagents/service/core/application/errors/invitecommand"
	dominvite "naokiagents/service/core/domain/invite"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	if cmd.InviteID == "" {
		return Response{}, fmt.Errorf("%w", invitecommand.ErrInviteIDRequired)
	}

	deleted, err := uc.tokens.DeletePendingByID(ctx, cmd.OrganizationID, cmd.InviteID)
	if err != nil {
		return Response{}, fmt.Errorf("delete invitation: %w", err)
	}
	if !deleted {
		return Response{}, fmt.Errorf("%w", dominvite.ErrNotFound)
	}

	return Response{}, nil
}
