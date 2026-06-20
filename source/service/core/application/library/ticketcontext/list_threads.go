package ticketcontext

import (
	"context"
	"fmt"
)

// ListThreads returns thread summaries for a ticket after org scope check.
func ListThreads(ctx context.Context, r Repos, scope JobScope, ticketID string) ([]ThreadSummary, error) {
	if _, _, err := ResolveTicket(ctx, r, scope, ticketID); err != nil {
		return nil, err
	}
	threads, _, err := r.Tickets.ListThreads(ctx, ticketID, 0, 100)
	if err != nil {
		return nil, fmt.Errorf("list threads: %w", err)
	}
	out := make([]ThreadSummary, 0, len(threads))
	for _, th := range threads {
		out = append(out, ThreadSummary{ID: th.ID, Type: th.Type})
	}
	return out, nil
}

// GetThread loads a thread and messages after resolving the parent ticket org scope.
func GetThread(ctx context.Context, r Repos, scope JobScope, threadID string, messageLimit int) (ThreadDetail, error) {
	if messageLimit <= 0 {
		messageLimit = 30
	}
	if messageLimit > 50 {
		messageLimit = 50
	}
	th, err := r.Tickets.GetThreadByID(ctx, threadID)
	if err != nil {
		return ThreadDetail{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return ThreadDetail{}, ErrInaccessible
	}
	if _, _, err := ResolveTicket(ctx, r, scope, th.TicketID); err != nil {
		return ThreadDetail{}, err
	}
	msgs, _, err := r.Tickets.ListMessages(ctx, threadID, 0, messageLimit)
	if err != nil {
		return ThreadDetail{}, fmt.Errorf("list messages: %w", err)
	}
	return ThreadDetail{Thread: *th, Messages: msgs}, nil
}
