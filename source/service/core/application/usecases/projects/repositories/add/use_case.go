package add

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
}

func NewUseCase(
	projects output.ProjectRepository,
) *UseCase {
	return &UseCase{projects: projects}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project not found: %s", cmd.ProjectID)
	}

	repos := make([]project.Repository, len(cmd.Repos))
	for i, r := range cmd.Repos {
		bb := r.BaseBranch
		if bb == "" {
			bb = "main"
		}
		repos[i] = project.Repository{
			ProjectID:  p.ID,
			LocalPath:  r.LocalPath,
			Remote:     r.Remote,
			BaseBranch: bb,
		}
	}

	if err := u.projects.AddRepositories(ctx, repos); err != nil {
		return Response{}, fmt.Errorf("add repositories: %w", err)
	}

	items := make([]RepoItem, len(repos))
	for i, r := range repos {
		items[i] = RepoItem{
			ID:         r.ID,
			LocalPath:  r.LocalPath,
			Remote:     r.Remote,
			BaseBranch: r.BaseBranch,
		}
	}

	return Response{Repositories: items}, nil
}
