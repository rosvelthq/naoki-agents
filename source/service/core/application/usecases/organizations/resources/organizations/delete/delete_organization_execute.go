package delete

import (
	"context"
	"fmt"

	domorganization "naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	orgID := uc.currentOrg.ID()
	org, err := uc.orgs.GetByID(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrOrganizationNotFound)
	}

	hasProjects, err := uc.orgs.HasActiveProjects(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("check active projects: %w", err)
	}

	if err := uc.orgs.Delete(ctx, orgID); err != nil {
		return Response{}, fmt.Errorf("delete organization: %w", err)
	}

	var warning string
	if hasProjects {
		warning = "organization has active projects"
	}
	return Response{Warning: warning}, nil
}
