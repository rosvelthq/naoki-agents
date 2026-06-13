package delete

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := h.projects.Delete(ctx, cmd.OrganizationID, cmd.ProjectID); err != nil {
		return Response{}, fmt.Errorf("delete project: %w", err)
	}

	return Response{}, nil
}
