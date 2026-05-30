package publish

import (
	"context"
	"errors"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	publishlib "naokiagents/service/core/application/usecases/tickets/evaluation/publish/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.Response.Tickets) == 0 {
		return Response{}, errors.New("publishevaluation: result carries no ticket evaluations")
	}
	ticketID := cmd.Response.Tickets[0].TicketID

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{ticketID}, JobID: cmd.JobID, JobKind: string(job.KindEvaluation),
		Action: broadcastutil.ActionPublishingResult,
	})

	t, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket %s not found", ticketID)
	}

	thread, err := u.findOrCreateSystemThread(ctx, ticketID)
	if err != nil {
		return Response{}, err
	}

	existing, _, err := u.tickets.ListMessages(ctx, thread.ID, 0, 200)
	if err != nil {
		return Response{}, fmt.Errorf("list messages: %w", err)
	}
	for _, m := range existing {
		if publishlib.HasMarkerForJob(m.Message, cmd.JobID) {
			return Response{}, nil
		}
	}

	body := publishlib.Format(t.Name, publishlib.FormatInput{
		JobID:    cmd.Response.JobID,
		Tickets:  cmd.Response.Tickets,
		RepoKeys: cmd.Response.RepoKeys,
	})
	msg := ticket.Message{
		ThreadID:  thread.ID,
		AccountID: nil,
		Author:    ticket.AuthorAgent,
		Message:   body,
	}
	if _, _, err := u.tickets.CreateMessage(ctx, msg); err != nil {
		return Response{}, fmt.Errorf("create message: %w", err)
	}
	return Response{}, nil
}

func (u *UseCase) findOrCreateSystemThread(ctx context.Context, ticketID string) (ticket.Thread, error) {
	threads, _, err := u.tickets.ListThreads(ctx, ticketID, 0, 100)
	if err != nil {
		return ticket.Thread{}, fmt.Errorf("list threads: %w", err)
	}
	for _, th := range threads {
		if th.Type == ticket.ThreadSystem {
			return th, nil
		}
	}
	newThread := ticket.Thread{TicketID: ticketID, Type: ticket.ThreadSystem}
	id, err := u.tickets.CreateThread(ctx, newThread)
	if err != nil {
		return ticket.Thread{}, fmt.Errorf("create system thread: %w", err)
	}
	newThread.ID = id
	return newThread, nil
}
