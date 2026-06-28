package listactive

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("project id is required")
	}
	jobs, err := h.queue.ListActiveByProjectID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list active project jobs: %w", err)
	}
	views := make([]JobView, 0, len(jobs))
	for _, j := range jobs {
		views = append(views, JobView{
			ID:        j.ID,
			Kind:      j.Kind.String(),
			Status:    j.Status.String(),
			CreatedAt: j.CreatedAt,
		})
	}
	return Response{Jobs: views}, nil
}
