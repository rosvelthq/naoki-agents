package enqueue

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/jobenqueue"
	gitsyncbaseenqueue "naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
)

// Execute enqueues GIT_SYNC_BASE for the ticket (boot → merge → close).
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	ticketID := strings.TrimSpace(cmd.TicketID)
	if ticketID == "" {
		return Response{}, fmt.Errorf("gitsync enqueue: ticket_id is required")
	}
	t, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return Response{}, fmt.Errorf("gitsync enqueue: get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("gitsync enqueue: ticket %s not found", ticketID)
	}
	orgID := strings.TrimSpace(cmd.OrganizationID)
	if orgID == "" {
		orgID = t.OrganizationID
	}
	projectID := ""
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("gitsync enqueue: get tracker: %w", err)
	}
	if tracker != nil {
		projectID = tracker.ProjectID
		if orgID == "" {
			orgID = tracker.OrganizationID
		}
	}
	stored, err := u.dispatch.Enqueue(ctx, gitsyncbaseenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: orgID},
		TicketID:         ticketID,
		ProjectID:        projectID,
		BaseBranch:       strings.TrimSpace(cmd.BaseBranch),
		HeadBranch:       strings.TrimSpace(cmd.HeadBranch),
		PublishAfter:     cmd.PublishAfter,
	})
	if err != nil {
		return Response{}, fmt.Errorf("gitsync enqueue: %w", err)
	}
	if len(stored) == 0 {
		return Response{}, fmt.Errorf("gitsync enqueue: no job returned")
	}
	return Response{
		JobID:    stored[0].ID,
		TicketID: ticketID,
		JobKind:  string(stored[0].Kind),
	}, nil
}
