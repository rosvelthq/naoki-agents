package apply

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/jobenqueue"
	decompenqueue "naokiagents/service/core/application/library/jobenqueue/decomposition"
	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	evalapplib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply/library"
	evallib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	if len(cmd.Tickets) == 0 {
		return resp, fmt.Errorf("applyevaluation: result has no ticket evaluations")
	}

	ticketIDs := make([]string, len(cmd.Tickets))
	for i, e := range cmd.Tickets {
		ticketIDs[i] = e.TicketID
	}
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: ticketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation),
		Action: broadcastutil.ActionApplyingResults,
	})

	for _, e := range cmd.Tickets {
		evalID, nextJobID, err := u.applyOne(ctx, cmd.JobID, e, cmd.RepoKeys)
		if err != nil {
			return resp, err
		}
		resp.EvaluationIDs = append(resp.EvaluationIDs, evalID)
		if nextJobID != "" {
			resp.EnqueuedJobIDs = append(resp.EnqueuedJobIDs, nextJobID)
		}
	}
	return resp, nil
}

// applyOne handles the four writes for a single ticket evaluation.
func (u *UseCase) applyOne(ctx context.Context, jobID string, e evallib.TicketEvaluation, repoKeys []string) (
	evalID string, nextJobID string, err error,
) {
	t, err := u.tickets.GetByID(ctx, e.TicketID)
	if err != nil {
		return "", "", fmt.Errorf("get ticket %s: %w", e.TicketID, err)
	}
	if t == nil {
		return "", "", fmt.Errorf("ticket %s not found", e.TicketID)
	}

	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return "", "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", "", fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}

	verdict := ticket.NormalizeVerdict(e.Verdict, e.Confidence, u.cfg.AmbiguityThreshold)

	effort := e.Effort
	confidence := e.Confidence
	t.Effort = &effort
	t.Confidence = &confidence

	if err := u.tickets.Update(ctx, *t); err != nil {
		return "", "", fmt.Errorf("update ticket %s: %w", e.TicketID, err)
	}

	botActor := ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindEvaluation)}
	switch verdict {
	case ticket.VerdictAmbiguous, ticket.VerdictDecompose, ticket.VerdictUnworkable:
		if !evalapplib.IsDependencyBlocked(t) && u.ticketMove != nil {
			ag := ticket.AgenticAmbiguous
			switch verdict {
			case ticket.VerdictDecompose:
				ag = ticket.AgenticComplex
			case ticket.VerdictUnworkable:
				ag = ticket.AgenticUnworkable
			}
			if _, err := u.ticketMove.Move(ctx, e.TicketID, ticket.MoveCommand{
				Status:    ticket.StatusBlocked,
				Substatus: string(ticket.StatusBlocked),
				Agentic:   &ag,
				Actor:     botActor,
				Reason:    "evaluation verdict " + string(verdict),
			}); err != nil {
				return "", "", fmt.Errorf("ticket %s: move to blocked: %w", e.TicketID, err)
			}
		}
	case ticket.VerdictExecute:
		if t.Status == ticket.StatusToDo && u.ticketMove != nil {
			evaluated := ticket.AgenticEvaluated
			if _, err := u.ticketMove.Move(ctx, e.TicketID, ticket.MoveCommand{
				Status:    ticket.StatusToDo,
				Substatus: string(ticket.StatusToDo),
				Agentic:   &evaluated,
				Actor:     botActor,
				Reason:    "evaluation job finished",
			}); err != nil {
				return "", "", fmt.Errorf("ticket %s: move evaluated: %w", e.TicketID, err)
			}
		}
	}

	t, err = u.tickets.GetByID(ctx, e.TicketID)
	if err != nil {
		return "", "", fmt.Errorf("get ticket %s after move: %w", e.TicketID, err)
	}
	if t == nil {
		return "", "", fmt.Errorf("ticket %s not found", e.TicketID)
	}

	status := ticketevent.StatusSucceeded
	if verdict == ticket.VerdictAmbiguous {
		// AMBIGUOUS verdict is treated as a successful evaluation that
		// requires manual triage; not a failure of the worker itself.
		status = ticketevent.StatusInfo
	}
	var ids []string
	ids, err = u.append.Append(ctx, evalapplib.EvaluatedAppendRequest{
		TicketID: e.TicketID,
		Status:   status,
		JobID:    jobID,
		Payload: evalapplib.BuildEvaluatedPayload(
			verdict, e.Effort, e.Confidence, e.Summary, e.Reasoning, repoKeys,
		),
	})
	if err != nil {
		return "", "", fmt.Errorf("append evaluation event for %s: %w", e.TicketID, err)
	}
	evalID = ids[0]

	switch verdict {
	case ticket.VerdictDecompose:
		nextJobID, err = u.enqueueFollowUp(ctx, job.KindDecomposition, e.TicketID, evalID)
	case ticket.VerdictExecute:
		skip, gateErr := evalapplib.ShouldSkipExecutionEnqueue(ctx, u.tickets, t)
		if gateErr != nil {
			return "", "", fmt.Errorf("ticket %s: check execution gate: %w", e.TicketID, gateErr)
		}
		if !skip {
			nextJobID, err = u.enqueueFollowUp(ctx, job.KindExecution, e.TicketID, evalID)
		}
	}
	if err != nil {
		return "", "", err
	}
	return evalID, nextJobID, nil
}

// enqueueFollowUp writes a minimal-payload job referencing the evaluation
// event id. The downstream worker may use the ref to locate the prior
// evaluation's payload.
func (u *UseCase) enqueueFollowUp(ctx context.Context, kind job.Kind, ticketID, evaluationID string) (string, error) {
	ref := evaluationID
	t, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return "", fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	cfg := jobenqueue.JobConfiguration{OrgID: tracker.OrganizationID}

	var req interfaces.JobEnqueueRequest
	switch kind {
	case job.KindExecution:
		req = execenqueue.JobRequest{JobConfiguration: cfg, TicketID: ticketID, EvaluationRef: &ref}
	case job.KindDecomposition:
		req = decompenqueue.JobRequest{JobConfiguration: cfg, TicketID: ticketID, EvaluationRef: ref}
	default:
		return "", fmt.Errorf("unsupported follow-up kind %s", kind)
	}
	stored, err := u.dispatch.Enqueue(ctx, req)
	if err != nil {
		return "", err
	}
	return stored[0].ID, nil
}
