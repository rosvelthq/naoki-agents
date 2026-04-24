package update

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
}

func NewUseCase(trackers output.TicketTrackerRepository, tickets output.TicketRepository) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	tracker, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	changed := false
	if cmd.Name != nil && *cmd.Name != t.Name {
		t.Name = *cmd.Name
		changed = true
	}
	if cmd.Description != nil && *cmd.Description != t.Description {
		t.Description = *cmd.Description
		changed = true
	}
	if cmd.Priority != nil && *cmd.Priority != t.Priority {
		t.Priority = *cmd.Priority
		changed = true
	}
	if cmd.AssignedAgentID != nil {
		next := *cmd.AssignedAgentID
		switch {
		case next == "" && t.AssignedAgentID != nil:
			t.AssignedAgentID = nil
			changed = true
		case next != "" && (t.AssignedAgentID == nil || *t.AssignedAgentID != next):
			v := next
			t.AssignedAgentID = &v
			changed = true
		}
	}

	if changed {
		t.UpdatedAt = time.Now()
		if err := h.tickets.Update(ctx, *t); err != nil {
			return Response{}, fmt.Errorf("update ticket: %w", err)
		}
	}

	return Response{
		ID:              t.ID,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Complexity:      t.Complexity,
		AssignedAgentID: t.AssignedAgentID,
	}, nil
}
