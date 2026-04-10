package remove

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs     output.OrganizationRepository
	projects output.ProjectRepository
}

func NewUseCase(
	orgs output.OrganizationRepository,
	projects output.ProjectRepository,
) *UseCase {
	return &UseCase{orgs: orgs, projects: projects}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	org, err := h.orgs.GetByAccountID(ctx, cmd.AccountID)
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return nil, fmt.Errorf("organization not found")
	}

	p, err := h.projects.GetByName(ctx, org.ID, cmd.ProjectName)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("project not found: %s", cmd.ProjectName)
	}

	if err := h.projects.RemoveDirectives(ctx, p.ID, cmd.Kind, cmd.Name); err != nil {
		return nil, fmt.Errorf("remove directives: %w", err)
	}

	return &Response{}, nil
}
