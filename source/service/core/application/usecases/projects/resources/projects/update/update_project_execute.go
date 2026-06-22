package update

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := h.projects.Update(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.Name); err != nil {
		return Response{}, fmt.Errorf("update project: %w", err)
	}

	return Response{
		ID:   cmd.ProjectID,
		Name: cmd.Name,
	}, nil
}
