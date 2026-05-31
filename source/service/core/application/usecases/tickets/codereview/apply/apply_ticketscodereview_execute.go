package apply

import (
	"context"
	"encoding/json"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/jobenqueue"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response

	if cmd.Response.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.Response.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview),
			Action: broadcastutil.ActionApplyingResults,
		})
	}

	review := codereview.Review{
		TicketID:  cmd.Response.TicketID,
		AttemptID: cmd.Response.AttemptID,
		JobID:     cmd.JobID,
		Verdict:   cmd.Response.Verdict,
		Score:     cmd.Response.Score,
		Summary:   cmd.Response.Output.Summary,
		Findings:  cmd.Response.Output.Findings,
	}
	payload, err := json.Marshal(review)
	if err != nil {
		return resp, fmt.Errorf("marshal code_review payload: %w", err)
	}
	status := ticketevent.StatusSucceeded
	if cmd.Response.Verdict == codereview.VerdictReject {
		status = ticketevent.StatusFailed
	}
	reviewID, err := u.events.Append(ctx, ticketevent.Event{
		TicketID: cmd.Response.TicketID,
		Kind:     ticketevent.KindPreviewBooted,
		Status:   status,
		Payload:  payload,
	})
	if err != nil {
		return resp, fmt.Errorf("append code_review event: %w", err)
	}
	resp.ReviewID = reviewID

	if cmd.Response.TicketID != "" {
		if err := u.applyAgenticMoves(ctx, cmd.Response); err != nil {
			return resp, err
		}
	}

	if cmd.Response.Verdict == codereview.VerdictReject &&
		cmd.Response.TicketID != "" && cmd.Response.AttemptID != "" {
		jobID, err := u.enqueueExecution(ctx, cmd.Response.TicketID, cmd.Response.AttemptID)
		if err != nil {
			return resp, err
		}
		resp.EnqueuedJobID = jobID
	}

	return resp, nil
}

func (u *UseCase) applyAgenticMoves(ctx context.Context, result processcodereview.Response) error {
	if u.ticketMove == nil {
		return nil
	}
	t, err := u.tickets.GetByID(ctx, result.TicketID)
	if err != nil {
		return fmt.Errorf("get ticket %s: %w", result.TicketID, err)
	}
	if t == nil {
		return fmt.Errorf("ticket %s not found", result.TicketID)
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
	if _, err := u.ticketMove.Move(ctx, orgID, result.TicketID, ticket.MoveCommand{
		Status:    ticket.StatusInReview,
		Substatus: string(ticket.StatusInReview),
		Agentic:   &reviewed,
		Actor:     botActor,
		Reason:    "code review job finished",
	}); err != nil {
		return fmt.Errorf("ticket %s: move reviewed: %w", result.TicketID, err)
	}

	target := verdictToStatus(result.Verdict)
	if target == "" {
		return nil
	}
	final := ticket.MoveCommand{
		Status:    target,
		Substatus: string(target),
		Actor:     botActor,
		Reason:    "code review verdict " + string(result.Verdict),
	}
	switch result.Verdict {
	case codereview.VerdictApprove:
		automatic := ticket.AgenticAutomatic
		final.Agentic = &automatic
	case codereview.VerdictReject:
		final.Agentic = nil
	}
	if _, err := u.ticketMove.Move(ctx, orgID, result.TicketID, final); err != nil {
		return fmt.Errorf("ticket %s: move after review: %w", result.TicketID, err)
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
	payloadBytes, err := jobenqueue.Execution{TicketID: ticketID}.PayloadBytes()
	if err != nil {
		return "", fmt.Errorf("marshal EXECUTION payload: %w", err)
	}
	idem := fmt.Sprintf("ticket:%s:code_review_retry:%s", ticketID, attemptID)
	j, err := job.New(job.KindExecution, payloadBytes, idem)
	if err != nil {
		return "", fmt.Errorf("construct EXECUTION job: %w", err)
	}
	stored, err := u.queue.Enqueue(ctx, *j)
	if err != nil {
		return "", fmt.Errorf("enqueue EXECUTION job: %w", err)
	}
	return stored.ID, nil
}
