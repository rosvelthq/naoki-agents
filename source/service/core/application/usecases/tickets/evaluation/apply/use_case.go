// Package apply persists the structured outcome of an
// EVALUATION job onto the ticket aggregate and enqueues the next step
// in the flow described by flows.en.md §Ticket Evaluation Flow §3.
//
// It is the seam between "the agent decided X" and "the system reflects
// X". It writes:
//
//   - tickets.complexity / tickets.confidence (so the UI shows the latest
//     scoring on the ticket itself);
//   - tickets.status when the verdict requires Blocked;
//   - one append-only row in `tkt_events` (Kind=EVALUATION);
//   - one follow-up job in the queue when applicable
//     (DECOMPOSITION for COMPLEX, EXECUTION for MEDIUM_OR_LOWER).
package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

// Config tunes the use case. Zero values pick reasonable defaults.
type Config struct {
	// AmbiguityThreshold is the confidence floor below which the
	// derived verdict is AMBIGUOUS regardless of complexity. Zero
	// selects [ticket.DefaultAmbiguityThreshold].
	AmbiguityThreshold int
}

// UseCase orchestrates the four writes described in the package doc.
type UseCase struct {
	tickets   output.TicketRepository
	events    output.TicketEventRepository
	queue     output.JobQueue
	broadcast interfaces.BroadcastService
	cfg       Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	events output.TicketEventRepository,
	queue output.JobQueue,
	broadcast interfaces.BroadcastService,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:   tickets,
		events:    events,
		queue:     queue,
		broadcast: broadcast,
		cfg:       cfg,
	}
}

// Command forwards the worker's Result — re-running the LLM call
// here would be wasteful.
type Command struct {
	interfaces.UseCaseBaseCommand
	JobID  string
	Result processevaluation.Result
}

type Response struct {
	interfaces.UseCaseBaseResult

	// EvaluationIDs is one entry per ticket processed (same order as
	// Result.Tickets). Each is a tkt_events row id.
	EvaluationIDs []string

	// EnqueuedJobIDs lists the follow-up jobs created (DECOMPOSITION /
	// EXECUTION). May be shorter than EvaluationIDs when verdicts include
	// AMBIGUOUS (no enqueue).
	EnqueuedJobIDs []string
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	if len(cmd.Result.Tickets) == 0 {
		return resp, fmt.Errorf("applyevaluation: result has no ticket evaluations")
	}

	ticketIDs := make([]string, len(cmd.Result.Tickets))
	for i, e := range cmd.Result.Tickets {
		ticketIDs[i] = e.TicketID
	}
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: ticketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation),
		Action: broadcastutil.ActionApplyingResults,
	})

	for _, e := range cmd.Result.Tickets {
		evalID, nextJobID, err := u.applyOne(ctx, cmd.JobID, e)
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
func (u *UseCase) applyOne(ctx context.Context, jobID string, e processevaluation.TicketEvaluation) (
	evalID string, nextJobID string, err error,
) {
	t, err := u.tickets.GetByID(ctx, e.TicketID)
	if err != nil {
		return "", "", fmt.Errorf("get ticket %s: %w", e.TicketID, err)
	}
	if t == nil {
		return "", "", fmt.Errorf("ticket %s not found", e.TicketID)
	}

	verdict := ticket.DeriveVerdict(e.Complexity, e.Confidence, u.cfg.AmbiguityThreshold)

	complexity := e.Complexity
	confidence := e.Confidence
	t.Complexity = &complexity
	t.Confidence = &confidence

	if verdict == ticket.VerdictAmbiguous || verdict == ticket.VerdictComplex {
		ag := ticket.AgenticAmbiguous
		if verdict == ticket.VerdictComplex {
			ag = ticket.AgenticComplex
		}
		if _, err := t.Move(ticket.Move{
			Status:    ticket.StatusBlocked,
			Substatus: string(ticket.StatusBlocked),
			Agentic:   &ag,
			Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "evaluation"},
			Reason:    "evaluation verdict " + string(verdict),
		}); err != nil {
			return "", "", fmt.Errorf("ticket %s: move to blocked: %w", e.TicketID, err)
		}
	}

	if err := u.tickets.Update(ctx, *t); err != nil {
		return "", "", fmt.Errorf("update ticket %s: %w", e.TicketID, err)
	}

	srcRef := jobID
	row := ticket.Evaluation{
		TicketID:   e.TicketID,
		Verdict:    verdict,
		Complexity: e.Complexity,
		Confidence: e.Confidence,
		Summary:    e.Summary,
		Reasoning:  e.Reasoning,
		Source:     ticket.EvaluationSourceAutomated,
		SourceRef:  &srcRef,
	}
	payload, err := json.Marshal(row)
	if err != nil {
		return "", "", fmt.Errorf("marshal evaluation payload: %w", err)
	}
	status := ticketevent.StatusSucceeded
	if verdict == ticket.VerdictAmbiguous {
		// AMBIGUOUS verdict is treated as a successful evaluation that
		// requires manual triage; not a failure of the worker itself.
		status = ticketevent.StatusInfo
	}
	evalID, err = u.events.Append(ctx, ticketevent.Event{
		TicketID: e.TicketID,
		Kind:     ticketevent.KindEvaluated,
		Status:   status,
		Payload:  payload,
	})
	if err != nil {
		return "", "", fmt.Errorf("append evaluation event for %s: %w", e.TicketID, err)
	}

	if t.Status == ticket.StatusBlocked && u.queue != nil {
		if err := enqueueOutboundCheck(ctx, u.queue, e.TicketID); err != nil {
			return "", "", fmt.Errorf("enqueue outbound check: %w", err)
		}
	}

	switch verdict {
	case ticket.VerdictComplex:
		nextJobID, err = u.enqueueFollowUp(ctx, job.KindDecomposition, e.TicketID, evalID)
	case ticket.VerdictMediumOrLower:
		nextJobID, err = u.enqueueFollowUp(ctx, job.KindExecution, e.TicketID, evalID)
	}
	if err != nil {
		return "", "", err
	}
	return evalID, nextJobID, nil
}

func enqueueOutboundCheck(ctx context.Context, q output.JobQueue, ticketID string) error {
	scope := outbound.Scope{Kind: outbound.ScopeTicket, Value: ticketID}
	payload := job.MarshalOutboundCheckPayload(job.OutboundCheckPayload{Scope: scope})
	idem := fmt.Sprintf("outbound:%s:%s", scope.Kind, scope.Value)
	j, err := job.New(job.KindOutboundCheck, payload, idem)
	if err != nil {
		return fmt.Errorf("construct outbound check job: %w", err)
	}
	j.LockKey = idem
	if _, err := q.Enqueue(ctx, *j); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	return nil
}

// enqueueFollowUp writes a minimal-payload job referencing the evaluation
// event id. The downstream worker may use the ref to locate the prior
// evaluation's payload.
func (u *UseCase) enqueueFollowUp(ctx context.Context, kind job.Kind, ticketID, evaluationID string) (string, error) {
	ref := evaluationID
	payloadBytes, err := json.Marshal(processevaluation.Payload{
		Tickets:    []string{ticketID},
		SummaryRef: &ref,
	})
	if err != nil {
		return "", fmt.Errorf("marshal %s payload: %w", kind, err)
	}
	idem := fmt.Sprintf("ticket:%s:%s", ticketID, strings.ToLower(string(kind)))
	j, err := job.New(kind, payloadBytes, idem)
	if err != nil {
		return "", fmt.Errorf("construct %s job: %w", kind, err)
	}
	stored, err := u.queue.Enqueue(ctx, *j)
	if err != nil {
		return "", fmt.Errorf("enqueue %s job: %w", kind, err)
	}
	return stored.ID, nil
}
