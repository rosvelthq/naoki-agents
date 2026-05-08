// Package apply persists the structured outcome of an EXECUTION job onto
// the ticket aggregate.
//
//   - Update the (already-RUNNING) ticket_executions row to its terminal
//     status, with branch / SHA / diff / counters / completed_at.
//   - Transition the ticket: Succeeded → Reviewing; GaveUp → Blocked;
//     Failed / Aborted → Todo.
//
// CODE_REVIEW enqueueing happens in the publish step, where PR numbers are
// known. Apply is the durable-state-only step and runs even on GaveUp so
// the audit row lands.
package apply

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates the writes described in the package doc.
type UseCase struct {
	tickets    output.TicketRepository
	executions output.TicketExecutionRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case.
func NewUseCase(
	tickets output.TicketRepository,
	executions output.TicketExecutionRepository,
) *UseCase {
	return &UseCase{tickets: tickets, executions: executions}
}

// Command carries the digested input.
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is the originating EXECUTION job UUID.
	JobID string

	// Result is the process step's output. Result.Attempt.ID identifies
	// the row to Update.
	Result processexecution.Result
}

// Response surfaces the IDs the use case produced.
type Response struct {
	interfaces.UseCaseBaseResult

	// AttemptID is the ticket_executions row updated by this call.
	AttemptID string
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

	return resp, nil
}

// transitionTicket maps the attempt status onto a ticket-status branch.
// Succeeded targets StatusReviewing (a "PR opens in publish" semantic);
// GaveUp → Blocked (agent cannot make progress); Failed/Aborted → Todo
// (transient; ticket is retryable).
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
//   - Succeeded      → Reviewing (publish will open the PR)
//   - GaveUp         → Blocked   (UNWORKABLE; agent cannot make progress)
//   - Failed/Aborted → Todo      (transient failure; ticket is retryable)
func targetStatus(s ticketexecution.Status) ticket.Status {
	switch s {
	case ticketexecution.StatusSucceeded:
		return ticket.StatusReviewing
	case ticketexecution.StatusGaveUp:
		return ticket.StatusBlocked
	case ticketexecution.StatusFailed,
		ticketexecution.StatusAborted:
		return ticket.StatusTodo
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
