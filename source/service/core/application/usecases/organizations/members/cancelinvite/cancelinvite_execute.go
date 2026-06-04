package cancelinvite

import (
	"context"
	"fmt"

	dominvite "naokiagents/service/core/domain/invite"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", dominvite.ErrOrganizationIDRequired)
	}
	if cmd.InviteID == "" {
		return Response{}, fmt.Errorf("%w", dominvite.ErrInviteIDRequired)
	}

	deleted, err := u.tokens.DeletePendingByID(ctx, cmd.OrganizationID, cmd.InviteID)
	if err != nil {
		return Response{}, fmt.Errorf("delete invitation: %w", err)
	}
	if !deleted {
		return Response{}, fmt.Errorf("%w", dominvite.ErrNotFound)
	}

	return Response{}, nil
}
