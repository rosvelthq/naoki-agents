package add

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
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

	repos := make([]project.Repository, len(cmd.Repos))
	for i, r := range cmd.Repos {
		repos[i] = project.Repository{
			ProjectID: p.ID,
			LocalPath: r.LocalPath,
			Remote:    r.Remote,
		}
	}

	if err := u.projects.AddRepositories(ctx, repos); err != nil {
		return nil, fmt.Errorf("add repositories: %w", err)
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
