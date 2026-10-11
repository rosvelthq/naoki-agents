package thread

import "time"

type Type string

const (
	TypeDiscussion Type = "DISCUSSION"
	TypeSystem     Type = "SYSTEM"
	TypeChat       Type = "CHAT"
	TypeAssistant  Type = "ASSISTANT"
	TypeNaokifile  Type = "NAOKIFILE"
)

// RequiresTicket is true when a thr_ticket_threads row is expected.
func (t Type) RequiresTicket() bool {
	return t != TypeAssistant && t != TypeNaokifile
}

// AllowsReplies reports whether parent_message_id is permitted (L-MSG-02).
func (t Type) AllowsReplies() bool {
	return t == TypeDiscussion
}

// AllowsHumanMessageCreate reports whether humans may POST prose via a messages API.
// DISCUSSION uses the ticket generic route; NAOKIFILE uses Lab-scoped routes (D-NFL-08).
func (t Type) AllowsHumanMessageCreate() bool {
	return t == TypeDiscussion || t == TypeNaokifile
}

// AllowsHTTPCreate reports whether POST /v1/tickets/{id}/threads may create this type (D-THR-10).
func (t Type) AllowsHTTPCreate() bool {
	return t == TypeDiscussion || t == TypeChat
}

// IsSingletonPerTicket is true when at most one thread of this type may attach to a ticket.
func (t Type) IsSingletonPerTicket() bool {
	return t == TypeSystem
}

// Thread is org-scoped (D-THR-02). TicketID is empty when there is no
// thr_ticket_threads row (e.g. ASSISTANT).
type Thread struct {
	ID             string
	OrganizationID string
	TicketID       string
	Type           Type
	Title          *string
	// Name is an optional display label; empty falls back to the type label.
	Name string
	// AssignedAgentID is the agent a thread's messages route to (nil = none).
	AssignedAgentID *string
	CreatedBy       *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	ArchivedAt      *time.Time
}
