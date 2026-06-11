package list

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	items, err := u.agents.ListByOrganization(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("list agents: %w", err)
	}
	return Response{Agents: items}, nil
}
