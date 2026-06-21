package apply

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	codereviewapplib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/apply/library"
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
	status := ticketevent.StatusSucceeded
	if cmd.Verdict == codereview.VerdictReject {
		status = ticketevent.StatusFailed
	}
	ids, err := u.append.Append(ctx, codereviewapplib.ReviewedAppendRequest{
		TicketID: cmd.TicketID,
		Status:   status,
		JobID:    cmd.JobID,
		Review:   review,
	})
	if err != nil {
		return resp, fmt.Errorf("append code_review event: %w", err)
	}
	reviewID := ids[0]
	resp.ReviewID = reviewID

	if cmd.TicketID != "" {
		if err := u.applyAgenticMoves(ctx, cmd); err != nil {
			return resp, err
		}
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

	agentic := verdictToAgentic(cmd.Verdict)
	if agentic == "" {
		return nil
	}
	if _, err := u.ticketMove.Move(ctx, orgID, cmd.TicketID, ticket.MoveCommand{
		Status:    ticket.StatusInReview,
		Substatus: string(ticket.StatusInReview),
		Agentic:   &agentic,
		Actor:     botActor,
		Reason:    "code review verdict " + string(cmd.Verdict),
	}); err != nil {
		return fmt.Errorf("ticket %s: move after review: %w", cmd.TicketID, err)
	}
	return nil
}

func verdictToAgentic(v codereview.Verdict) ticket.Agentic {
	switch v {
	case codereview.VerdictApprove:
		return ticket.AgenticApproved
	case codereview.VerdictReject:
		return ticket.AgenticRejected
	default:
		return ""
	}
}
