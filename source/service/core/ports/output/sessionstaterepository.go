package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticket"
)

// SessionStateRepository persists lease and thread metadata for INTERACTIVE tickets.
type SessionStateRepository interface {
	// Ensure inserts session state when missing for the ticket.
	Ensure(ctx context.Context, ticketID, chatThreadID, worklogThreadID string) error
	GetByTicketID(ctx context.Context, ticketID string) (*ticket.SessionState, error)
	AcquireSendLease(ctx context.Context, ticketID, accountID, leaseID string, timeout time.Duration) (ticket.SessionLeaseAcquireResult, error)
	// TouchSendLease refreshes current_send_started_at while the lease is held so
	// crash recovery can expire leases that are no longer heartbeating.
	TouchSendLease(ctx context.Context, ticketID, leaseID string) error
	ReleaseSendLease(ctx context.Context, ticketID, leaseID string) error
	IncrementTurnCount(ctx context.Context, ticketID string) error
	SetThreadIDs(ctx context.Context, ticketID, chatThreadID, worklogThreadID string) error
}
