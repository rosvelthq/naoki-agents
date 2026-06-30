package ticket

import "time"

type Author string

const (
	AuthorUser   Author = "USER"
	AuthorAgent  Author = "AGENT"
	AuthorSystem Author = "SYSTEM"
)

type Message struct {
	ID             string
	OrganizationID string
	ThreadID       string
	AccountID *string
	Author    Author
	Message   string
	CreatedAt time.Time
}
