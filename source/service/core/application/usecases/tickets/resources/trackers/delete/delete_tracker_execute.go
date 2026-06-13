package delete

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := h.trackers.GetByID(ctx, cmd.TrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("tracker not found: %s", cmd.TrackerID)
	}
	if t.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("tracker not found: %s", cmd.TrackerID)
	}

	if err := h.trackers.Delete(ctx, t.ID); err != nil {
		return Response{}, fmt.Errorf("delete tracker: %w", err)
	}
	return Response{}, nil
}
