package finalize

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/ticketactionenqueue"
	crsystemthread "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/systemthread"
	publib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticket"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" || cmd.Verdict != codereview.VerdictApprove || !u.autoMerge {
		return Response{}, nil
	}
	if !cmd.MergeAttempted {
		return Response{}, nil
	}

	botActor := ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindCodeReview)}

	if cmd.MergeErr != nil {
		mergeFailed := ticket.AgenticMergeFailed
		if _, err := u.ticketMove.Move(ctx, cmd.TicketID, ticket.MoveCommand{
			Status:    ticket.StatusInReview,
			Substatus: string(ticket.StatusInReview),
			Agentic:   &mergeFailed,
			Actor:     botActor,
			Reason:    "code review merge failed",
		}); err != nil {
			return Response{}, fmt.Errorf("ticket %s: move merge failed: %w", cmd.TicketID, err)
		}
		u.postMergeFailureNote(ctx, cmd)
		return Response{}, nil
	}

	automatic := ticket.AgenticAutomatic
	if _, err := u.ticketMove.Move(ctx, cmd.TicketID, ticket.MoveCommand{
		Status:    ticket.StatusDone,
		Substatus: string(ticket.StatusDone),
		Agentic:   &automatic,
		Actor:     botActor,
		Reason:    "code review merged",
	}); err != nil {
		return Response{}, fmt.Errorf("ticket %s: move done after merge succeeded (reconcile manually): %w", cmd.TicketID, err)
	}

	if err := u.enqueueAfterMerge(ctx, cmd); err != nil {
		return Response{}, fmt.Errorf("enqueue naoki action after auto-merge (ticket already done): %w", err)
	}
	return Response{}, nil
}

func (u *UseCase) enqueueAfterMerge(ctx context.Context, cmd Command) error {
	if u.actionRuns == nil || u.dispatch == nil || u.trackers == nil {
		return nil
	}
	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return fmt.Errorf("tracker %s not found", t.TicketTrackerID)
	}
	occ := fmt.Sprintf("merge:%d", cmd.PRNumber)
	if cmd.PRNumber <= 0 {
		occ = "merge:auto:" + cmd.AttemptID
		if cmd.AttemptID == "" {
			occ = "merge:auto:" + cmd.TicketID
		}
	}
	_, err = ticketactionenqueue.AfterMerge(
		ctx, u.actionRuns, u.actionBinds, u.dispatch,
		tracker.OrganizationID, tracker.ProjectID, cmd.TicketID, occ,
	)
	return err
}

func (u *UseCase) MarkReviewFailed(ctx context.Context, ticketID, reason string) error {
	if ticketID == "" || u.ticketMove == nil {
		return nil
	}
	reviewFailed := ticket.AgenticReviewFailed
	botActor := ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindCodeReview)}
	if _, err := u.ticketMove.Move(ctx, ticketID, ticket.MoveCommand{
		Status:    ticket.StatusInReview,
		Substatus: string(ticket.StatusInReview),
		Agentic:   &reviewFailed,
		Actor:     botActor,
		Reason:    reason,
	}); err != nil {
		return fmt.Errorf("ticket %s: move review failed: %w", ticketID, err)
	}
	return nil
}

func (u *UseCase) postMergeFailureNote(ctx context.Context, cmd Command) {
	if u.tickets == nil || cmd.MergeErr == nil {
		return
	}
	thread, err := crsystemthread.FindOrCreate(ctx, u.tickets, cmd.TicketID)
	if err != nil {
		u.svcLog().Log(domainlog.NewWarn("codereview finalize: system thread for merge failure note",
			domainlog.Fields("ticket_id", cmd.TicketID, "job_id", cmd.JobID, "err", err.Error())))
		return
	}
	existing, _, err := u.tickets.ListMessages(ctx, thread.ID, 0, 200)
	if err != nil {
		u.svcLog().Log(domainlog.NewWarn("codereview finalize: list messages for merge failure note",
			domainlog.Fields("ticket_id", cmd.TicketID, "job_id", cmd.JobID, "err", err.Error())))
		return
	}
	markerID := publib.MergeFailedMarkerID(cmd.JobID)
	for _, m := range existing {
		if publib.HasMarkerForJob(m.Message, markerID) {
			return
		}
	}
	body := publib.FormatMergeFailedNote(cmd.JobID, cmd.RepoKey, cmd.PRNumber, cmd.MergeErr)
	msg := ticket.Message{
		ThreadID:  thread.ID,
		AccountID: nil,
		Author:    ticket.AuthorAgent,
		Message:   body,
	}
	if _, _, err := u.tickets.CreateMessage(ctx, msg); err != nil {
		u.svcLog().Log(domainlog.NewWarn("codereview finalize: create merge failure note",
			domainlog.Fields("ticket_id", cmd.TicketID, "job_id", cmd.JobID, "err", err.Error())))
	}
}
