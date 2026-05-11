package output

import (
	"context"

	"naokiagents/service/core/domain/ticketevent"
)

// TicketEventRepository persists the append-only ticket event log.
type TicketEventRepository interface {
	// Append inserts one event row and returns the assigned UUID.
	Append(ctx context.Context, e ticketevent.Event) (string, error)
}
