package delete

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

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := h.projects.Delete(ctx, cmd.OrganizationID, cmd.ProjectID); err != nil {
		return Response{}, fmt.Errorf("delete project: %w", err)
	}

	return Response{}, nil
}
