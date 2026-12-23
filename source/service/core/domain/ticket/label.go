package ticket

import "time"

type Label struct {
	OrganizationID string
	TicketID       string
	Label          string
	CreatedAt      time.Time
}
