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
//   - one append-only row in `ticket_evaluations` (audit + summary store
//     referenced by the next job's payload);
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
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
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
//
// All four — ticket update, evaluation insert, status transition, and
// follow-up enqueue — should run inside one transaction (the worker's
// onResult callback owns that). The use case itself is repo-agnostic
// about transactions: callers pass a tx-bound ctx and the underlying
// adapters honour it.
type UseCase struct {
	tickets     output.TicketRepository
	evaluations output.TicketEvaluationRepository
	queue       output.JobQueue
	cfg         Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case. Every port is required.
func NewUseCase(
	tickets output.TicketRepository,
	evaluations output.TicketEvaluationRepository,
	queue output.JobQueue,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:     tickets,
		evaluations: evaluations,
		queue:       queue,
		cfg:         cfg,
	}
}

// Command carries the digested inputs. The Result is forwarded from the
// worker — re-running it here would mean re-spending an LLM call.
type Command struct {
	interfaces.UseCaseBaseCommand
	// JobID is the originating EVALUATION job UUID; stored as
	// SourceRef on the ticket_evaluations row.
	JobID  string
	Result processevaluation.Result
}

// Response surfaces the IDs the use case produced, for log lines /
// downstream wiring tests. Callers do not have to read it.
type Response struct {
	interfaces.UseCaseBaseResult

	// EvaluationIDs is one entry per ticket processed (same order as
	// Result.Tickets). Populated even when no follow-up job is enqueued.
	EvaluationIDs []string

	// EnqueuedJobIDs lists the follow-up jobs created (DECOMPOSITION /
	// EXECUTION). May be shorter than EvaluationIDs when verdicts include
	// AMBIGUOUS (no enqueue).
	EnqueuedJobIDs []string
}

// Execute applies the result. See package doc for the writes performed.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	if len(cmd.Result.Tickets) == 0 {
		return resp, fmt.Errorf("applyevaluation: result has no ticket evaluations")
	}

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

	// 1. Mutate the in-memory ticket. Complexity/Confidence land on the
	//    aggregate so the API surfaces the latest scoring without
	//    cross-referencing ticket_evaluations.
	complexity := e.Complexity
	confidence := e.Confidence
	t.Complexity = &complexity
	t.Confidence = &confidence

	// 2. Apply the status branch. Use TransitionTo so domain rules
	//    (validTransitions) hold; same-state transitions are no-ops.
	if verdict == ticket.VerdictAmbiguous || verdict == ticket.VerdictComplex {
		if _, err := t.TransitionTo(ticket.StatusBlocked); err != nil {
			return "", "", fmt.Errorf("ticket %s: transition to Blocked: %w", e.TicketID, err)
		}
	}

	if err := u.tickets.Update(ctx, *t); err != nil {
		return "", "", fmt.Errorf("update ticket %s: %w", e.TicketID, err)
	}

	// 3. Append the evaluation row.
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
	evalID, err = u.evaluations.Create(ctx, row)
	if err != nil {
		return "", "", fmt.Errorf("create ticket_evaluation for %s: %w", e.TicketID, err)
	}

	// 4. Enqueue the follow-up.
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

// enqueueFollowUp writes a minimal-payload job referencing the evaluation
// summary by UUID. The downstream worker (stub today) loads the summary
// from `ticket_evaluations` instead of receiving it inline.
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
