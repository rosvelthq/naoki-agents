package ticketcontext

import (
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

// Snapshot is the rich read model for a single ticket.
type Snapshot struct {
	Ticket       ticket.Ticket
	ProjectID    string
	Labels       []string
	Relations    ticket.Relations
	ThreadTitles []ThreadSummary
	Events       []ticketevent.Event
	EvalExcerpt  string
}

// ThreadSummary is a lightweight thread row for listing.
type ThreadSummary struct {
	ID   string
	Type ticket.ThreadType
}

// ThreadDetail includes messages for get_thread.
type ThreadDetail struct {
	Thread   ticket.Thread
	Messages []ticket.Message
}

// RelationRow is one relation edge with peer metadata when accessible.
type RelationRow struct {
	Role           string
	Type           ticket.RelationType
	PeerTicketID   string
	PeerName       string
	PeerStatus     ticket.Status
	PeerProjectID  string
}

// ListTicketRow is a compact ticket row for list operations.
type ListTicketRow struct {
	ID          string
	Name        string
	Status      ticket.Status
	ProjectID   string
	Description string
}

// ActivityRow is one event in activity listing.
type ActivityRow struct {
	ID        string
	Kind      ticketevent.Kind
	Status    ticketevent.Status
	CreatedAt string
	Summary   string
}
