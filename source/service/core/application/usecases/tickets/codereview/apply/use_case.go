// Package apply persists the CODE_REVIEW verdict and moves the ticket.
//
//   - Append one row to `code_reviews` (audit).
//   - APPROVE: ticket Reviewing → Done.
//   - REJECT:  ticket Reviewing → Doing, enqueue new KindExecution job so
//     the agent gets another attempt.
package apply

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates the apply step for a CODE_REVIEW job.
type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	events     output.TicketEventRepository
	queue      output.JobQueue
	broadcast interfaces.BroadcastService
	ticketMove     ticketmove.TicketMoveService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events output.TicketEventRepository,
	queue output.JobQueue,
	broadcast interfaces.BroadcastService,
	ticketMove ticketmove.TicketMoveService,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		events:     events,
		queue:      queue,
		broadcast:  broadcast,
		ticketMove:      ticketMove,
	}
}

type Command struct {
	interfaces.UseCaseBaseCommand

	JobID  string
	Result processcodereview.Result
}

type Response struct {
	interfaces.UseCaseBaseResult

	// ReviewID is the code_reviews row created by this call.
	ReviewID string

	// EnqueuedJobID is the follow-up EXECUTION job, when one was
	// enqueued (REJECT verdict only). Empty otherwise.
	EnqueuedJobID string
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response

	if cmd.Result.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.Result.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview),
			Action: broadcastutil.ActionApplyingResults,
		})
	}

	review := codereview.Review{
		TicketID:  cmd.Result.TicketID,
		AttemptID: cmd.Result.AttemptID,
		JobID:     cmd.JobID,
		Verdict:   cmd.Result.Verdict,
		Score:     cmd.Result.Score,
		Summary:   cmd.Result.Output.Summary,
		Findings:  cmd.Result.Output.Findings,
	}
	payload, err := json.Marshal(review)
	if err != nil {
		return resp, fmt.Errorf("marshal code_review payload: %w", err)
	}
	status := ticketevent.StatusSucceeded
	if cmd.Result.Verdict == codereview.VerdictReject {
		status = ticketevent.StatusFailed
	}
	reviewID, err := u.events.Append(ctx, ticketevent.Event{
		TicketID: cmd.Result.TicketID,
		Kind:     ticketevent.KindPreviewBooted,
		Status:   status,
		Payload:  payload,
	})
	if err != nil {
		return resp, fmt.Errorf("append code_review event: %w", err)
	}
	resp.ReviewID = reviewID

	if cmd.Result.TicketID != "" {
		if err := u.applyAgenticMoves(ctx, cmd.Result); err != nil {
			return resp, err
		}
	}

	if cmd.Result.Verdict == codereview.VerdictReject &&
		cmd.Result.TicketID != "" && cmd.Result.AttemptID != "" {
		jobID, err := u.enqueueExecution(ctx, cmd.Result.TicketID, cmd.Result.AttemptID)
		if err != nil {
			return resp, err
		}
		resp.EnqueuedJobID = jobID
	}

	return resp, nil
}

func (u *UseCase) applyAgenticMoves(ctx context.Context, result processcodereview.Result) error {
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
	payloadBytes, err := json.Marshal(processevaluation.Payload{
		Tickets: []string{ticketID},
	})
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
