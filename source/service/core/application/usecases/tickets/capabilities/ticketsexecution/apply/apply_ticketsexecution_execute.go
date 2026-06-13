package apply

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	applib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response
	if u.moveSvc == nil {
		return resp, fmt.Errorf("applyexecution: TicketMoveService is required")
	}
	att := cmd.Attempt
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

	return resp, nil
}

func (u *UseCase) RecordExecutedEvent(ctx context.Context, cmd applib.RecordCommand) (RecordResponse, error) {
	var resp RecordResponse
	att := cmd.Attempt
	if att.ID == "" {
		return resp, fmt.Errorf("applyexecution: result attempt has no ID")
	}
	if att.TicketID == "" {
		return resp, fmt.Errorf("applyexecution: result attempt has no TicketID")
	}
	if !att.Status.IsTerminal() {
		return resp, fmt.Errorf("applyexecution: attempt status %q is not terminal", att.Status)
	}

	eventID, err := u.appendExecutedEvent(ctx, cmd.JobID, att, cmd.FinalMessage, cmd.PullRequests)
	if err != nil {
		return resp, err
	}
	resp.EventID = eventID
	return resp, nil
}

func (u *UseCase) appendExecutedEvent(
	ctx context.Context,
	jobID string,
	att ticketexecution.Attempt,
	finalMessage string,
	pullRequests []execpayload.PullRequestRef,
) (string, error) {
	if existingID, ok, err := u.existingExecutedEventID(ctx, att.TicketID, att.ID); err != nil {
		return "", err
	} else if ok {
		return existingID, nil
	}

	ids, err := u.append.Append(ctx, applib.ExecutedAppendRequest{
		TicketID: att.TicketID,
		Status:   applib.EventStatus(att.Status),
		JobID:    jobID,
		Payload:  applib.BuildExecutedPayload(att, finalMessage, pullRequests),
	})
	if err != nil {
		return "", fmt.Errorf("append execution event: %w", err)
	}
	return ids[0], nil
}

func (u *UseCase) existingExecutedEventID(ctx context.Context, ticketID, attemptID string) (string, bool, error) {
	ev, err := u.events.FindExecutedByAttemptID(ctx, ticketID, attemptID)
	if err != nil {
		return "", false, fmt.Errorf("lookup executed event: %w", err)
	}
	if ev == nil {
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
	if t.Status == ticket.StatusBlocked && target == ticket.StatusToDo {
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
