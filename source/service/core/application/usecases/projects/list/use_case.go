package list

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
	summaries, total, err := h.projects.List(ctx, cmd.OrganizationID, cmd.Offset, cmd.Limit)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	items := make([]ProjectItem, len(summaries))
	for i, s := range summaries {
		items[i] = ProjectItem{
			Name:         s.Name,
			Repositories: s.Repositories,
		}
	}

	return &Response{Items: items, Total: total}, nil
}
