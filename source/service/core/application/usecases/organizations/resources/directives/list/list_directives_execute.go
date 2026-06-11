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
	items, err := u.directives.ListByOrganization(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("list directives: %w", err)
	}
	return Response{Directives: items}, nil
}
