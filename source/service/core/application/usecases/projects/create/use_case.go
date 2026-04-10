package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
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

	p := project.Project{
		Name:           cmd.Name,
		BaseBranch:     cmd.BaseBranch,
		OrganizationID: org.ID,
	}

	if _, err := h.projects.Create(ctx, p); err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}

	return &Response{
		Name:       p.Name,
		BaseBranch: p.BaseBranch,
	}, nil
}
