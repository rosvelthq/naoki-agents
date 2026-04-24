package publish

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Command carries the digested inputs for [UseCase.Execute]. The Result
// is passed alongside the JobID because the worker already has both in
// hand.
type Command struct {
	interfaces.UseCaseBaseCommand
	// JobID is the originating EVALUATION job UUID; embedded in the
	// published comment as an idempotency marker.
	JobID  string
	Result processevaluation.Result
}

// Response is intentionally empty — the caller owns the downstream
// transition (Complete) and has no need for per-call output.
type Response struct {
	interfaces.UseCaseBaseResult
}

// UseCase posts the evaluation comment on the ticket's SYSTEM thread.
// Idempotent on the embedded marker.
type UseCase struct {
	tickets output.TicketRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase returns a fresh UseCase. The ticket repository must be
// non-nil; the worker wiring ensures it.
func NewUseCase(tickets output.TicketRepository) *UseCase {
	return &UseCase{tickets: tickets}
}

// Execute posts the formatted evaluation comment on the ticket. It is
// safe to call more than once per job ID — a second call finds the
// marker and returns without inserting.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.Result.Tickets) == 0 {
		return Response{}, errors.New("publishevaluation: result carries no ticket evaluations")
	}
	// v1 posts against a single ticket. Plural is reserved for follow-up
	// evaluations after a CodeReview blocker.
	ticketID := cmd.Result.Tickets[0].TicketID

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
		if HasMarkerForJob(m.Message, cmd.JobID) {
			return Response{}, nil
		}
	}

	body := Format(t.Name, cmd.Result)
	msg := ticket.Message{
		ThreadID:  thread.ID,
		AccountID: nil, // bot identity; not tied to a human account
		Author:    ticket.AuthorAgent,
		Message:   body,
	}
	if _, err := u.tickets.CreateMessage(ctx, msg); err != nil {
		return Response{}, fmt.Errorf("create message: %w", err)
	}
	return Response{}, nil
}

// findOrCreateSystemThread returns the ticket's SYSTEM thread, creating
// one on first publish.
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
