package get

import (
	"context"
	"fmt"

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

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	p, err := h.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("project not found: %s", cmd.ProjectID)
	}

	repos, _, err := h.projects.ListRepositories(ctx, p.ID, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("list repositories: %w", err)
	}

	directives, _, err := h.projects.ListDirectives(ctx, p.ID, nil, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("list directives: %w", err)
	}

	repoItems := make([]RepoItem, len(repos))
	for i, r := range repos {
		repoItems[i] = RepoItem{
			LocalPath: r.LocalPath,
			Remote:    r.Remote,
		}
	}

	directiveItems := make([]DirectiveItem, len(directives))
	for i, d := range directives {
		directiveItems[i] = DirectiveItem{
			Kind:    d.Kind,
			Name:    d.Name,
			Content: d.Content,
		}
	}

	return &Response{
		Name:         p.Name,
		BaseBranch:   p.BaseBranch,
		Repositories: repoItems,
		Directives:   directiveItems,
	}, nil
}
