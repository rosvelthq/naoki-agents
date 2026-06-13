package list

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := h.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project not found: %s", cmd.ProjectID)
	}

	items, total, err := h.trackers.ListByProject(ctx, cmd.ProjectID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list trackers: %w", err)
	}

	out := make([]TrackerSummary, len(items))
	for i, t := range items {
		out[i] = TrackerSummary{
			ID:          t.ID,
			Name:        t.Name,
			Alias:       t.Alias,
			Integration: string(t.Integration),
		}
	}
	return Response{Items: out, Total: total}, nil
}
