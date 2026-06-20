package ticketcontext

import (
	"context"
	"fmt"

	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

const (
	defaultEventLimit = 25
	maxEventLimit     = 50
)

// LoadTicket builds a Snapshot after org scope resolution.
func LoadTicket(ctx context.Context, r Repos, scope JobScope, ticketID string) (Snapshot, error) {
	tk, projectID, err := ResolveTicket(ctx, r, scope, ticketID)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{
		Ticket:    *tk,
		ProjectID: projectID,
	}
	if r.Tickets != nil {
		if labels, _, err := r.Tickets.ListLabels(ctx, ticketID, 0, 100); err != nil {
			return Snapshot{}, fmt.Errorf("list labels: %w", err)
		} else {
			for _, l := range labels {
				snap.Labels = append(snap.Labels, l.Label)
			}
		}
		rels, _, err := r.Tickets.ListRelations(ctx, ticketID, 0, 200)
		if err != nil {
			return Snapshot{}, fmt.Errorf("list relations: %w", err)
		}
		snap.Relations = ticket.NewRelations(ticketID, rels)
		threads, _, err := r.Tickets.ListThreads(ctx, ticketID, 0, 100)
		if err != nil {
			return Snapshot{}, fmt.Errorf("list threads: %w", err)
		}
		for _, th := range threads {
			snap.ThreadTitles = append(snap.ThreadTitles, ThreadSummary{ID: th.ID, Type: th.Type})
		}
	}
	if r.Events != nil {
		events, _, err := r.Events.ListByTicket(ctx, ticketID, 0, defaultEventLimit)
		if err != nil {
			return Snapshot{}, fmt.Errorf("list events: %w", err)
		}
		snap.Events = events
		ev, err := r.Events.LastByKind(ctx, ticketID, ticketevent.KindEvaluated)
		if err != nil {
			return Snapshot{}, fmt.Errorf("last evaluated: %w", err)
		}
		if ev != nil {
			snap.EvalExcerpt = evalpayload.TechnicalMessage(ev.Payload)
			if snap.EvalExcerpt == "" {
				snap.EvalExcerpt = evalpayload.DisplayMessage(ev.Payload)
			}
		}
	}
	return snap, nil
}
