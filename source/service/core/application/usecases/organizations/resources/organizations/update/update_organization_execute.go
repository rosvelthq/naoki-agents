package update

import (
	"context"
	"fmt"
	"strings"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	domorganization "naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrNameRequired)
	}

	org, err := uc.orgs.GetByID(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrOrganizationNotFound)
	}

	org.Name = name
	if err := uc.orgs.Update(ctx, *org); err != nil {
		return Response{}, fmt.Errorf("update organization: %w", err)
	}

	return Response{Organization: *org}, nil
}
