// Package apply persists the CODE_REVIEW verdict and transitions the ticket.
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
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates the apply step for a CODE_REVIEW job.
type UseCase struct {
	tickets output.TicketRepository
	events  output.TicketEventRepository
	queue   output.JobQueue
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case. All ports are required.
func NewUseCase(
	tickets output.TicketRepository,
	events output.TicketEventRepository,
	queue output.JobQueue,
) *UseCase {
	return &UseCase{tickets: tickets, events: events, queue: queue}
}

// Command carries the job-level inputs for the apply step.
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is the originating CODE_REVIEW job UUID.
	JobID string

	// Result is the process step's output.
	Result processcodereview.Result
}

// Response surfaces the IDs the use case produced.
type Response struct {
	interfaces.UseCaseBaseResult

	// ReviewID is the code_reviews row created by this call.
	ReviewID string

	// EnqueuedJobID is the follow-up EXECUTION job, when one was
	// enqueued (REJECT verdict only). Empty otherwise.
	EnqueuedJobID string
}

// Execute runs the apply flow. See package doc for the writes performed.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response

	// 1. Audit row → tkt_events Kind=PREVIEW.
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

	// 2. Ticket transition — only when this review is ticket-scoped.
	if cmd.Result.TicketID != "" {
		if err := u.transitionTicket(ctx, cmd.Result); err != nil {
			return resp, err
		}
	}

	// 3. On REJECT with ticket context: enqueue a fresh EXECUTION attempt.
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

func (u *UseCase) transitionTicket(ctx context.Context, result processcodereview.Result) error {
	t, err := u.tickets.GetByID(ctx, result.TicketID)
	if err != nil {
		return fmt.Errorf("get ticket %s: %w", result.TicketID, err)
	}
	if t == nil {
		return fmt.Errorf("ticket %s not found", result.TicketID)
	}

	target := verdictToStatus(result.Verdict)
	if target == "" || t.Status == target {
		return nil
	}
	if _, err := t.TransitionTo(target); err != nil {
		return fmt.Errorf("ticket %s: transition %s→%s: %w",
			result.TicketID, t.Status, target, err)
	}
	if err := u.tickets.Update(ctx, *t); err != nil {
		return fmt.Errorf("update ticket %s: %w", result.TicketID, err)
	}
	return nil
}

func verdictToStatus(v codereview.Verdict) ticket.Status {
	switch v {
	case codereview.VerdictApprove:
		return ticket.StatusDone
	case codereview.VerdictReject:
		return ticket.StatusDoing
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
