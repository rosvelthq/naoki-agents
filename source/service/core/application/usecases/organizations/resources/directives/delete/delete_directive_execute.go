package delete

import (
	"context"
	"fmt"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	domorganization "naokiagents/service/core/domain/organization"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	if cmd.DirectiveID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrDirectiveIDRequired)
	}
	d, err := u.directives.GetByID(ctx, cmd.OrganizationID, cmd.DirectiveID)
	if err != nil {
		return Response{}, fmt.Errorf("get directive: %w", err)
	}
	if d == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrDirectiveNotFound)
	}
	if err := u.directives.Delete(ctx, cmd.OrganizationID, cmd.DirectiveID); err != nil {
		return Response{}, fmt.Errorf("delete directive: %w", err)
	}
	return Response{}, nil
}
