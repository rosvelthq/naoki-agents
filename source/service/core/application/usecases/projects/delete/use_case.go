package delete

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
	if err := h.projects.Delete(ctx, cmd.OrganizationID, cmd.ProjectID); err != nil {
		return nil, fmt.Errorf("delete project: %w", err)
	}

	return &Response{}, nil
}
