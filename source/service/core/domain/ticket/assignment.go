package ticket

import "time"

// TicketAgent links a ticket to an org catalog agent (v1: one per ticket).
type TicketAgent struct {
	ID             string
	OrganizationID string
	TicketID       string
	AgentID        string
	CreatedAt      time.Time
}

// TicketMember links a ticket to a person (account). A ticket may have many
// member assignees. Members never trigger automated execution — only an
// assigned agent does (see TicketAgent).
type TicketMember struct {
	ID             string
	OrganizationID string
	TicketID       string
	AccountID      string
	CreatedAt      time.Time
}
