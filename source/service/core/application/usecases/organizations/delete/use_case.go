package deleteorganization

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs output.OrganizationRepository
}

func NewUseCase(orgs output.OrganizationRepository) *UseCase {
	return &UseCase{orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("organization id is required")
	}

	org, err := uc.orgs.GetByID(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("organization not found")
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
