// Package apply persists the structured outcome of an EXECUTION job onto
// the ticket aggregate and (optionally) enqueues a follow-up CODE_REVIEW
// job. Mirrors the evaluation/apply step:
//
//   - Update the (already-RUNNING) ticket_executions row to its terminal
//     status, with branch / SHA / diff / counters / completed_at.
//   - Transition the ticket: Succeeded → Reviewing; GaveUp / Failed /
//     Aborted → Blocked.
//   - On Succeeded only, enqueue CODE_REVIEW (behind a config flag while
//     that worker doesn't exist yet).
//
// Apply is the durable-state-only step. Pushing the branch and opening
// the PR is the publish phase (Phase EG). Apply runs even on GaveUp so
// the audit row lands.
package apply

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// Config tunes the use case.
type Config struct {
	// EnqueueCodeReview gates the follow-up CODE_REVIEW enqueue. Off by
	// default in v1; flip on once the CODE_REVIEW worker lands. Sourced
	// from the EXECUTION_ENQUEUE_CODE_REVIEW env var at wiring time.
	EnqueueCodeReview bool
}

// UseCase orchestrates the writes described in the package doc.
//
// All three writes — execution-row update, ticket transition, follow-up
// enqueue — should run inside one transaction (the worker's onResult
// callback owns that).
type UseCase struct {
	tickets    output.TicketRepository
	executions output.TicketExecutionRepository
	queue      output.JobQueue
	cfg        Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case. Every port is required.
func NewUseCase(
	tickets output.TicketRepository,
	executions output.TicketExecutionRepository,
	queue output.JobQueue,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		executions: executions,
		queue:      queue,
		cfg:        cfg,
	}
}

// Command carries the digested input. The Result is forwarded from the
// worker — re-running it here would mean re-spending an LLM call.
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is the originating EXECUTION job UUID.
	JobID string

	// Result is the process step's output. Result.Attempt.ID identifies
	// the row to Update.
	Result processexecution.Result
}

// Response surfaces the IDs the use case produced, for log lines /
// downstream wiring tests.
type Response struct {
	interfaces.UseCaseBaseResult

	// AttemptID is the ticket_executions row updated by this call.
	AttemptID string

	// EnqueuedJobID is the CODE_REVIEW follow-up job, when one was
	// enqueued (Succeeded + EnqueueCodeReview). Empty otherwise.
	EnqueuedJobID string
}

// Execute applies the result. See package doc for the writes performed.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	att := cmd.Result.Attempt
	if att.ID == "" {
		return resp, fmt.Errorf("applyexecution: result attempt has no ID")
	}
	if att.TicketID == "" {
		return resp, fmt.Errorf("applyexecution: result attempt has no TicketID")
	}
	if !att.Status.IsTerminal() {
		return resp, fmt.Errorf("applyexecution: attempt %s status %q is not terminal",
			att.ID, att.Status)
	}

	// 1. Update the attempt row to its terminal state.
	if err := u.executions.Update(ctx, att); err != nil {
		return resp, fmt.Errorf("update execution %s: %w", att.ID, err)
	}
	resp.AttemptID = att.ID

	// 2. Persist per-repo outcomes (one row per project repo touched).
	// Plan 02 places at most one entry here; Plan 03 fans out to N.
	for i, o := range cmd.Result.Outcomes {
		o.AttemptID = att.ID
		id, err := u.executions.InsertWorkspaceOutcome(ctx, o)
		if err != nil {
			return resp, fmt.Errorf("insert workspace outcome %d: %w", i, err)
		}
		cmd.Result.Outcomes[i].ID = id
	}

	// 3. Transition the ticket per the verdict.
	if err := u.transitionTicket(ctx, att); err != nil {
		return resp, err
	}

	// 4. Enqueue CODE_REVIEW on Succeeded, behind the config flag.
	if att.Status == ticketexecution.StatusSucceeded && u.cfg.EnqueueCodeReview {
		jobID, err := u.enqueueCodeReview(ctx, att.TicketID, att.ID)
		if err != nil {
			return resp, err
		}
		resp.EnqueuedJobID = jobID
	}
	return resp, nil
}

// transitionTicket maps the attempt status onto a ticket-status branch.
// Succeeded targets StatusReviewing (a "PR opens in publish" semantic);
// the agent-blocking branches all land on StatusBlocked.
//
// The validTransitions table doesn't allow Todo→Reviewing directly, so
// we step through Doing when needed. Same-state transitions are no-ops.
func (u *UseCase) transitionTicket(ctx context.Context, att ticketexecution.Attempt) error {
	t, err := u.tickets.GetByID(ctx, att.TicketID)
	if err != nil {
		return fmt.Errorf("get ticket %s: %w", att.TicketID, err)
	}
	if t == nil {
		return fmt.Errorf("ticket %s not found", att.TicketID)
	}

	target := targetStatus(att.Status)
	if target == "" || t.Status == target {
		return nil
	}

	// Walk through the transition table when a single hop isn't valid.
	for _, hop := range transitionPath(t.Status, target) {
		if _, err := t.TransitionTo(hop); err != nil {
			return fmt.Errorf("ticket %s: transition %s→%s: %w",
				att.TicketID, t.Status, hop, err)
		}
	}
	if err := u.tickets.Update(ctx, *t); err != nil {
		return fmt.Errorf("update ticket %s: %w", att.TicketID, err)
	}
	return nil
}

// targetStatus is the per-verdict ticket status branch.
func targetStatus(s ticketexecution.Status) ticket.Status {
	switch s {
	case ticketexecution.StatusSucceeded:
		return ticket.StatusReviewing
	case ticketexecution.StatusGaveUp,
		ticketexecution.StatusFailed,
		ticketexecution.StatusAborted:
		return ticket.StatusBlocked
	default:
		return ""
	}
}

// transitionPath returns the sequence of statuses needed to walk from
// `from` to `to` through the validTransitions table. Direct hops return
// a single-element slice; if no path is known, returns the direct hop
// (TransitionTo will surface the validation error to the caller).
func transitionPath(from, to ticket.Status) []ticket.Status {
	if from.CanTransitionTo(to) {
		return []ticket.Status{to}
	}
	// Reviewing is reachable only from Doing, so funnel through Doing
	// when the ticket hasn't been picked up yet (e.g. Todo).
	if to == ticket.StatusReviewing && from.CanTransitionTo(ticket.StatusDoing) {
		return []ticket.Status{ticket.StatusDoing, ticket.StatusReviewing}
	}
	return []ticket.Status{to}
}

// enqueueCodeReview writes a CODE_REVIEW job whose payload references the
// originating attempt by ID. The downstream worker doesn't exist yet; we
// still enqueue the row so the funnel shape is observable.
func (u *UseCase) enqueueCodeReview(ctx context.Context, ticketID, attemptID string) (string, error) {
	payloadBytes, err := json.Marshal(codeReviewPayload{
		TicketID:  ticketID,
		AttemptID: attemptID,
	})
	if err != nil {
		return "", fmt.Errorf("marshal CODE_REVIEW payload: %w", err)
	}
	idem := fmt.Sprintf("ticket:%s:code_review", ticketID)
	j, err := job.New(job.KindCodeReview, payloadBytes, idem)
	if err != nil {
		return "", fmt.Errorf("construct CODE_REVIEW job: %w", err)
	}
	stored, err := u.queue.Enqueue(ctx, *j)
	if err != nil {
		return "", fmt.Errorf("enqueue CODE_REVIEW job: %w", err)
	}
	return stored.ID, nil
}

// codeReviewPayload is the minimal payload the (not-yet-existent)
// CODE_REVIEW worker will consume. Defined here rather than in a shared
// package because the consuming worker hasn't been written yet; once it
// lands, the type should move next to that worker.
type codeReviewPayload struct {
	TicketID  string `json:"ticket_id"`
	AttemptID string `json:"attempt_id"`
}
