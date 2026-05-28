// Package apply persists the structured outcome of an EXECUTION job onto
// the ticket aggregate.
//
//   - Append one terminal row to `tkt_events` (Kind=EXECUTED) carrying
//     the attempt + workspace outcomes as JSON payload.
//   - Transition the ticket: Succeeded → Reviewing; GaveUp → Blocked;
//     Failed / Aborted → Todo.
//
// CODE_REVIEW enqueueing happens in the publish step, where PR numbers are
// known. Apply is the durable-state-only step and runs even on GaveUp so
// the audit row lands.
package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates the writes described in the package doc.
//
// Outbound side-effects are no longer triggered here: the ticket's
// move into IN_REVIEW (or BLOCKED, or back to TO_DO) is what signals
// the orchestrator to enqueue an OUTBOUND_CHECK job, which the worker
// resolves into a (template, args) call against OutboundNotifier.
type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	events     output.TicketEventRepository
	broadcast interfaces.BroadcastService
	moveSvc ticketmove.TicketMoveService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events output.TicketEventRepository,
	broadcast interfaces.BroadcastService,
	moveSvc ticketmove.TicketMoveService,
) *UseCase {
	return &UseCase{
		tickets:   tickets,
		trackers:  trackers,
		events:    events,
		broadcast: broadcast,
		moveSvc:   moveSvc,
	}
}

type Command struct {
	interfaces.UseCaseBaseCommand

	JobID  string
	Result processexecution.Result
}

type Response struct {
	interfaces.UseCaseBaseResult

	// AttemptID is the tkt_events row id for the EXECUTED event.
	AttemptID string
}

// executionPayload is the JSON shape persisted under
// tkt_events.payload for Kind=EXECUTED rows. It folds the loop-level
// Attempt with the per-workspace outcomes into a single document.
type executionPayload struct {
	Attempt    ticketexecution.Attempt            `json:"attempt"`
	Workspaces []ticketexecution.WorkspaceOutcome `json:"workspaces,omitempty"`
	// FailureMessage is the process-step detail (setup stderr, gate notes).
	// Omitted on success.
	FailureMessage string `json:"failure_message,omitempty"`
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	att := cmd.Result.Attempt
	if att.TicketID == "" {
		return resp, fmt.Errorf("applyexecution: result attempt has no TicketID")
	}
	if !att.Status.IsTerminal() {
		return resp, fmt.Errorf("applyexecution: attempt status %q is not terminal", att.Status)
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{att.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution),
		Action: broadcastutil.ActionApplyingResults,
	})

	payload, err := json.Marshal(executionPayload{
		Attempt:        att,
		Workspaces:     cmd.Result.Outcomes,
		FailureMessage: strings.TrimSpace(cmd.Result.FinalMessage),
	})
	if err != nil {
		return resp, fmt.Errorf("marshal execution payload: %w", err)
	}
	status := statusFor(att.Status)
	id, err := u.events.Append(ctx, ticketevent.Event{
		TicketID: att.TicketID,
		Kind:     ticketevent.KindExecuted,
		Status:   status,
		Payload:  payload,
	})
	if err != nil {
		return resp, fmt.Errorf("append execution event: %w", err)
	}
	resp.AttemptID = id

	if err := u.moveTicket(ctx, att); err != nil {
		return resp, err
	}

	return resp, nil
}

// statusFor maps ticketexecution status onto a tkt_events status.
func statusFor(s ticketexecution.Status) ticketevent.Status {
	switch s {
	case ticketexecution.StatusSucceeded:
		return ticketevent.StatusSucceeded
	default:
		return ticketevent.StatusFailed
	}
}

// moveTicket maps the attempt status onto a ticket-status branch.
// Succeeded targets StatusInReview (a "PR opens in publish" semantic);
// GaveUp → Blocked (agent cannot make progress); Failed/Aborted → Todo
// (transient; ticket is retryable).
func (u *UseCase) moveTicket(ctx context.Context, att ticketexecution.Attempt) error {
	if u.moveSvc == nil {
		return nil
	}
	t, err := u.tickets.GetByID(ctx, att.TicketID)
	if err != nil {
		return fmt.Errorf("get ticket %s: %w", att.TicketID, err)
	}
	if t == nil {
		return fmt.Errorf("ticket %s not found", att.TicketID)
	}

	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	orgID := tracker.OrganizationID

	target := targetStatus(att.Status)
	if target == "" || t.Status == target {
		return nil
	}

	botActor := ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)}
	hops := transitionPath(t.Status, target)
	for i, hop := range hops {
		move := ticket.MoveCommand{
			Status:    hop,
			Substatus: string(hop),
			Actor:     botActor,
			Reason:    "execution apply",
		}
		if i == len(hops)-1 {
			switch target {
			case ticket.StatusInReview:
				// agentic set when CODE_REVIEW is enqueued in publish
			case ticket.StatusBlocked:
				unworkable := ticket.AgenticUnworkable
				move.Agentic = &unworkable
			case ticket.StatusToDo:
				returned := ticket.AgenticReturned
				move.Agentic = &returned
			}
		}
		if _, err := u.moveSvc.Move(ctx, orgID, att.TicketID, move); err != nil {
			return fmt.Errorf("ticket %s: move %s: %w", att.TicketID, hop, err)
		}
		t, err = u.tickets.GetByID(ctx, att.TicketID)
		if err != nil {
			return fmt.Errorf("get ticket %s after move: %w", att.TicketID, err)
		}
		if t == nil {
			return fmt.Errorf("ticket %s not found", att.TicketID)
		}
	}
	return nil
}

// targetStatus is the per-verdict ticket status branch.
func targetStatus(s ticketexecution.Status) ticket.Status {
	switch s {
	case ticketexecution.StatusSucceeded:
		return ticket.StatusInReview
	case ticketexecution.StatusGaveUp:
		return ticket.StatusBlocked
	case ticketexecution.StatusFailed,
		ticketexecution.StatusAborted:
		return ticket.StatusToDo
	default:
		return ""
	}
}

// transitionPath returns the sequence of statuses needed to walk from
// `from` to `to` through the validTransitions table.
func transitionPath(from, to ticket.Status) []ticket.Status {
	if from.CanTransitionTo(to) {
		return []ticket.Status{to}
	}
	if to == ticket.StatusInReview && from.CanTransitionTo(ticket.StatusInProgress) {
		return []ticket.Status{ticket.StatusInProgress, ticket.StatusInReview}
	}
	return []ticket.Status{to}
}
