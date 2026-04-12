package ticket

import "time"

type Label struct {
	TicketID  string
	Label     string
	CreatedAt time.Time
}
