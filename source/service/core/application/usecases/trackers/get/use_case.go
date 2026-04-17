package get

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type UseCase struct {
	trackers output.TicketTrackerRepository
}

func NewUseCase(trackers output.TicketTrackerRepository) *UseCase {
	return &UseCase{trackers: trackers}
}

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

	return Response{
		ID:          t.ID,
		Name:        t.Name,
		Alias:       t.Alias,
		Integration: string(t.Integration),
	}, nil
}
