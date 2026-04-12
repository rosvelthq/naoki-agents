package ticket

import "time"

// TicketCreated is emitted when a new ticket is created.
type TicketCreated struct {
	TicketID        string
	TicketTrackerID string
	Name            string
	OccurredAt      time.Time
}

// TicketStatusChanged is emitted when a ticket transitions between statuses.
type TicketStatusChanged struct {
	TicketID        string
	TicketTrackerID string
	OldStatus       Status
	NewStatus       Status
	OccurredAt      time.Time
}

// TicketBlocked is emitted when a ticket transitions to BLOCKED.
type TicketBlocked struct {
	TicketID   string
	BlockerID  string
	OccurredAt time.Time
}

// TicketUnblocked is emitted when a blocker is resolved and the ticket
// transitions out of BLOCKED.
type TicketUnblocked struct {
	TicketID          string
	ResolvedBlockerID string
	OccurredAt        time.Time
}

// TicketDecomposed is emitted when a ticket is split into children.
type TicketDecomposed struct {
	ParentID   string
	ChildIDs   []string
	OccurredAt time.Time
}
