package list

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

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

	repos, total, err := u.projects.ListRepositories(ctx, p.ID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list repositories: %w", err)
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

	return Response{Repositories: items, Total: total}, nil
}
