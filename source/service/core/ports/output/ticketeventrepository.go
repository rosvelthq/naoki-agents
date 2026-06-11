package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticketevent"
)

// TicketEventRepository persists the append-only ticket event log.
type TicketEventRepository interface {
	// Append inserts one event row and returns the assigned UUID.
	Append(ctx context.Context, e ticketevent.Event) (string, error)
	// GetByID returns one event by primary key, or (nil, nil) when missing.
	GetByID(ctx context.Context, id string) (*ticketevent.Event, error)
	// LastByKind returns the most recent event for (ticketID, kind), or
	// (nil, nil) when no event matches.
	LastByKind(ctx context.Context, ticketID string, kind ticketevent.Kind) (*ticketevent.Event, error)
	// FindExecutedByAttemptID returns the EXECUTED event whose payload attempt.id
	// matches attemptID, or (nil, nil) when missing.
	FindExecutedByAttemptID(ctx context.Context, ticketID, attemptID string) (*ticketevent.Event, error)
	// CountByKindSince returns the count of events for (ticketID, kind)
	// with created_at > since.
	CountByKindSince(ctx context.Context, ticketID string, kind ticketevent.Kind, since time.Time) (int, error)
	// ListByTicket returns append-only events for ticketID, newest first.
	ListByTicket(ctx context.Context, ticketID string, offset, limit int) ([]ticketevent.Event, int, error)
}
