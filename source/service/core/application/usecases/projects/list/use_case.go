package list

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

	summaries, err := h.projects.List(ctx, org.ID)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	items := make([]ProjectItem, len(summaries))
	for i, s := range summaries {
		items[i] = ProjectItem{
			Name:         s.Name,
			Repositories: s.Repositories,
			IssTrackers:  s.IssTrackers,
		}
	}

	return &Response{Items: items}, nil
}
