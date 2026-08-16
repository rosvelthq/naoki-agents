package output

import "context"

// ThreadRepository is owned by the Threads module. It only queries thr_* tables.
type ThreadRepository interface {
	// CountNonSystemByTicket counts attached threads whose type is not SYSTEM.
	CountNonSystemByTicket(ctx context.Context, organizationID, ticketID string) (int64, error)
}
