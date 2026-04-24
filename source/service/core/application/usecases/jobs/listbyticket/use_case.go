// Package listbyticket returns the queue history for a ticket, newest
// first. It backs the workbench "Evaluation status" badge — plan 04 §
// Step 5 — and has no write side-effects.
package listbyticket

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// Command is the input. OrganizationID is carried for symmetry with other
// list use cases even though the job queue itself is not org-scoped — a
// stronger isolation layer lands with plan 15.
type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	TicketID       string
}

// Response carries the list, sliced down to a workbench-friendly shape.
type Response struct {
	interfaces.UseCaseBaseResult
	Items []Item
}

// Item is the per-row projection.
type Item struct {
	ID          string
	Kind        string
	Status      string
	Attempt     int
	MaxAttempts int
	Note        string
	CreatedAt   string
	StartedAt   string
	FinishedAt  string
}

// UseCase is the read handler.
type UseCase struct {
	queue output.JobQueue
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the use case to a JobQueue.
func NewUseCase(queue output.JobQueue) *UseCase {
	return &UseCase{queue: queue}
}

// Execute returns the ticket's jobs, newest first.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("ticket_id is required")
	}
	jobs, err := u.queue.ListByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("list jobs: %w", err)
	}
	items := make([]Item, 0, len(jobs))
	for _, j := range jobs {
		items = append(items, itemFromJob(j))
	}
	return Response{Items: items}, nil
}

func itemFromJob(j job.Job) Item {
	it := Item{
		ID:          j.ID,
		Kind:        j.Kind.String(),
		Status:      j.Status.String(),
		Attempt:     j.Attempt,
		MaxAttempts: j.MaxAttempts,
		Note:        j.Note,
		CreatedAt:   j.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if j.StartedAt != nil {
		it.StartedAt = j.StartedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	if j.FinishedAt != nil {
		it.FinishedAt = j.FinishedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	return it
}
