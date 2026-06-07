package delete

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	domorganization "naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}

	org, err := uc.orgs.GetByID(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrOrganizationNotFound)
	}

	hasProjects, err := uc.orgs.HasActiveProjects(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("check active projects: %w", err)
	}

	if err := uc.orgs.Delete(ctx, cmd.OrganizationID); err != nil {
		return Response{}, fmt.Errorf("delete organization: %w", err)
	}

	var warning string
	if hasProjects {
		warning = "organization has active projects"
	}
	return Response{Warning: warning}, nil
}
