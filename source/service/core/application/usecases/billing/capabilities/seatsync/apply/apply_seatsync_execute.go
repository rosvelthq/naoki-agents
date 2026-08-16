package apply

import (
	"context"
	"strings"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	orgID := strings.TrimSpace(cmd.OrganizationID)
	if orgID == "" {
		return Response{}, billingcommand.ErrOrganizationIDRequired
	}
	if err := uc.subs.SyncSeats(ctx, orgID); err != nil {
		return Response{}, err
	}
	return Response{}, nil
}
