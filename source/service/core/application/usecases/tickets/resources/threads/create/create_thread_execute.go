package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/ticket"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	trk, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if trk == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	tt := ticket.ThreadType(cmd.Type)
	if !tt.RequiresTicket() {
		return Response{}, ticket.ErrAssistantThreadEndpoint
	}
	if tt == ticket.ThreadSystem {
		return Response{}, ticket.ErrSystemThreadHTTPCreate
	}
	if !tt.AllowsHTTPCreate() {
		return Response{}, fmt.Errorf("thread type %s cannot be created via this endpoint", tt)
	}

	if err := h.entitlements.Check(ctx, interfaces.EntitlementCheck{
		OrganizationID: trk.OrganizationID,
		Feature:        billing.FeatureThreadsPerTicket,
		Requested:      1,
		SubjectID:      cmd.TicketID,
	}); err != nil {
		return Response{}, err
	}

	// An empty assigned-agent id means "no agent" (same contract as update's
	// clear). Coerce it to nil so it is stored as NULL instead of hitting the
	// assigned_agent_id UUID column with an empty string — a thread may have no
	// agent and any number of human members.
	assignedAgentID := cmd.AssignedAgentID
	if assignedAgentID != nil && *assignedAgentID == "" {
		assignedAgentID = nil
	}

	thread := ticket.Thread{
		TicketID:        cmd.TicketID,
		Type:            tt,
		Name:            cmd.Name,
		AssignedAgentID: assignedAgentID,
	}
	id, err := h.tickets.CreateThread(ctx, thread)
	if err != nil {
		return Response{}, fmt.Errorf("create thread: %w", err)
	}

	for _, accountID := range cmd.MemberIDs {
		if accountID == "" {
			continue
		}
		if err := h.tickets.AddThreadMember(ctx, id, accountID); err != nil {
			return Response{}, fmt.Errorf("add thread member: %w", err)
		}
	}

	return Response{ID: id}, nil
}
