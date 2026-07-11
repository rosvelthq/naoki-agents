package ticket

import "time"

// SessionState holds per-ticket lease and thread pointers for INTERACTIVE sessions.
type SessionState struct {
	OrganizationID string
	TicketID       string

	CurrentSendID        *string
	CurrentSendAccountID *string
	CurrentSendStartedAt *time.Time

	TurnCount int

	ChatThreadID    *string
	WorklogThreadID *string

	CreatedAt time.Time
	UpdatedAt time.Time
}

// SessionLeaseAcquireResult reports the outcome of a send-lease acquire attempt.
type SessionLeaseAcquireResult string

const (
	SessionLeaseAcquired SessionLeaseAcquireResult = "acquired"
	SessionLeaseBusy     SessionLeaseAcquireResult = "busy"
	SessionLeaseNotFound SessionLeaseAcquireResult = "not_found"
)
