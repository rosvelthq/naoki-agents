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
