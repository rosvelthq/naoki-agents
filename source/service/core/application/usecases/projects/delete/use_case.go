package delete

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

	if err := h.projects.Delete(ctx, org.ID, cmd.Name); err != nil {
		return nil, fmt.Errorf("delete project: %w", err)
	}

	return &Response{}, nil
}
