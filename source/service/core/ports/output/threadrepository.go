package output

import (
	"context"
	"time"
)

// ThreadRepository is owned by the Threads module. It only queries thr_* tables.
type ThreadRepository interface {
	// CountNonSystemByTicket counts attached threads whose type is not SYSTEM.
	CountNonSystemByTicket(ctx context.Context, organizationID, ticketID string) (int64, error)
	// LastActivityByTickets returns when the newest message entered any thread of
	// each ticket. Tickets without messages are absent from the map.
	LastActivityByTickets(ctx context.Context, organizationID string, ticketIDs []string) (map[string]time.Time, error)
}
