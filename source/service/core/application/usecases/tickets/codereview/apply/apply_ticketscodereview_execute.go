package apply

import (
	"context"
	"encoding/json"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/jobenqueue"
	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response

	if cmd.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview),
			Action: broadcastutil.ActionApplyingResults,
		})
	}

	review := codereview.Review{
		TicketID:  cmd.TicketID,
		AttemptID: cmd.AttemptID,
		JobID:     cmd.JobID,
		Verdict:   cmd.Verdict,
		Score:     cmd.Score,
		Summary:   cmd.Review.Summary,
		Findings:  cmd.Review.Findings,
	}
	payload, err := json.Marshal(review)
	if err != nil {
		return resp, fmt.Errorf("marshal code_review payload: %w", err)
	}
	status := ticketevent.StatusSucceeded
	if cmd.Verdict == codereview.VerdictReject {
		status = ticketevent.StatusFailed
	}
	reviewID, err := u.events.Append(ctx, ticketevent.Event{
		TicketID: cmd.TicketID,
		Kind:     ticketevent.KindPreviewBooted,
		Status:   status,
		Payload:  payload,
	})
	if err != nil {
		return resp, fmt.Errorf("append code_review event: %w", err)
	}
	resp.ReviewID = reviewID

	if cmd.TicketID != "" {
		if err := u.applyAgenticMoves(ctx, cmd); err != nil {
			return resp, err
		}
	}

	if cmd.Verdict == codereview.VerdictReject &&
		cmd.TicketID != "" && cmd.AttemptID != "" {
		jobID, err := u.enqueueExecution(ctx, cmd.TicketID, cmd.AttemptID)
		if err != nil {
			return resp, err
		}
		resp.EnqueuedJobID = jobID
	}

	return resp, nil
}

func (u *UseCase) applyAgenticMoves(ctx context.Context, cmd Command) error {
	if u.ticketMove == nil {
		return nil
	}
	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return fmt.Errorf("get ticket %s: %w", cmd.TicketID, err)
	}
	if t == nil {
		return fmt.Errorf("ticket %s not found", cmd.TicketID)
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	orgID := tracker.OrganizationID
	botActor := ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindCodeReview)}

	reviewed := ticket.AgenticReviewed
	if _, err := u.ticketMove.Move(ctx, orgID, cmd.TicketID, ticket.MoveCommand{
		Status:    ticket.StatusInReview,
		Substatus: string(ticket.StatusInReview),
		Agentic:   &reviewed,
		Actor:     botActor,
		Reason:    "code review job finished",
	}); err != nil {
		return fmt.Errorf("ticket %s: move reviewed: %w", cmd.TicketID, err)
	}

	target := verdictToStatus(cmd.Verdict)
	if target == "" {
		return nil
	}
	final := ticket.MoveCommand{
		Status:    target,
		Substatus: string(target),
		Actor:     botActor,
		Reason:    "code review verdict " + string(cmd.Verdict),
	}
	switch cmd.Verdict {
	case codereview.VerdictApprove:
		automatic := ticket.AgenticAutomatic
		final.Agentic = &automatic
	case codereview.VerdictReject:
		final.Agentic = nil
	}
	if _, err := u.ticketMove.Move(ctx, orgID, cmd.TicketID, final); err != nil {
		return fmt.Errorf("ticket %s: move after review: %w", cmd.TicketID, err)
	}
	return nil
}

func verdictToStatus(v codereview.Verdict) ticket.Status {
	switch v {
	case codereview.VerdictApprove:
		return ticket.StatusDone
	case codereview.VerdictReject:
		return ticket.StatusInProgress
	default:
		return ""
	}
}

func (u *UseCase) enqueueExecution(ctx context.Context, ticketID, attemptID string) (string, error) {
	req := execenqueue.JobRequest{
		TicketID: ticketID,
		JobConfiguration: jobenqueue.JobConfiguration{
			CustomIdempotencyKey: fmt.Sprintf("ticket:%s:code_review_retry:%s", ticketID, attemptID),
		},
	}
	stored, err := u.dispatch.Enqueue(ctx, req)
	if err != nil {
		return "", err
	}
	return stored[0].ID, nil
}
