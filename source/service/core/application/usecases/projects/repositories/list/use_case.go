package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	orgs     output.OrganizationRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	orgs output.OrganizationRepository,
) *UseCase {
	return &UseCase{projects: projects, orgs: orgs}
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	org, err := u.orgs.GetByAccountID(ctx, cmd.AccountID)
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return nil, fmt.Errorf("organization not found")
	}

	p, err := u.projects.GetByName(ctx, org.ID, cmd.ProjectName)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("project not found: %s", cmd.ProjectName)
	}

	repos, err := u.projects.ListRepositories(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list repositories: %w", err)
	}

	items := make([]RepoItem, len(repos))
	for i, r := range repos {
		items[i] = RepoItem{
			LocalPath: r.LocalPath,
			Remote:    r.Remote,
		}
	}

	return &Response{Repositories: items}, nil
}
