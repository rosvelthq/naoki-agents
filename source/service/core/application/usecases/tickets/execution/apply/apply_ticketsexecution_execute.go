package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	applib "naokiagents/service/core/application/usecases/tickets/execution/apply/library"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	if u.moveSvc == nil {
		return resp, fmt.Errorf("applyexecution: TicketMoveService is required")
	}
	att := cmd.Result.Attempt
	if att.ID == "" {
		return resp, fmt.Errorf("applyexecution: result attempt has no ID")
	}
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

	if err := u.moveTicket(ctx, att); err != nil {
		return resp, err
	}

	eventID, err := u.appendExecutedEvent(ctx, att, cmd.Result)
	if err != nil {
		return resp, err
	}
	resp.AttemptID = eventID

	return resp, nil
}

func (u *UseCase) appendExecutedEvent(ctx context.Context, att ticketexecution.Attempt, result processexecution.Result) (string, error) {
	if existingID, ok, err := u.existingExecutedEventID(ctx, att.TicketID, att.ID); err != nil {
		return "", err
	} else if ok {
		return existingID, nil
	}

	payload, err := json.Marshal(executionPayload{
		Attempt:        att,
		Workspaces:     result.Outcomes,
		FailureMessage: strings.TrimSpace(result.FinalMessage),
	})
	if err != nil {
		return "", fmt.Errorf("marshal execution payload: %w", err)
	}
	id, err := u.events.Append(ctx, ticketevent.Event{
		TicketID: att.TicketID,
		Kind:     ticketevent.KindExecuted,
		Status:   applib.EventStatus(att.Status),
		Payload:  payload,
	})
	if err != nil {
		return "", fmt.Errorf("append execution event: %w", err)
	}
	return id, nil
}

func (u *UseCase) existingExecutedEventID(ctx context.Context, ticketID, attemptID string) (string, bool, error) {
	ev, err := u.events.LastByKind(ctx, ticketID, ticketevent.KindExecuted)
	if err != nil {
		return "", false, fmt.Errorf("lookup executed event: %w", err)
	}
	if ev == nil {
		return "", false, nil
	}
	id, err := applib.ExecutedPayloadAttemptID(ev.Payload)
	if err != nil {
		return "", false, fmt.Errorf("decode executed payload: %w", err)
	}
	if id != attemptID {
		return "", false, nil
	}
	return ev.ID, true, nil
}

func (u *UseCase) moveTicket(ctx context.Context, att ticketexecution.Attempt) error {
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

	target := applib.TargetTicketStatus(att.Status)
	if target == "" || t.Status == target {
		return nil
	}

	botActor := ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)}
	hops, err := applib.TransitionPath(t.Status, target)
	if err != nil {
		return err
	}
	for i, hop := range hops {
		move := ticket.MoveCommand{
			Status:    hop,
			Substatus: string(hop),
			Actor:     botActor,
			Reason:    "execution apply",
		}
		if i == len(hops)-1 {
			move.Agentic = applib.FinalHopAgentic(target)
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
