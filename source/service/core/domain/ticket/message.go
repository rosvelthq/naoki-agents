package ticket

import "time"

type Author string

const (
	AuthorUser   Author = "USER"
	AuthorAgent  Author = "AGENT"
	AuthorSystem Author = "SYSTEM"
)

type Message struct {
	ID              string
	OrganizationID  string
	ThreadID        string
	ParentMessageID *string // nil = top-level; max depth 1 (app + DB tkt_messages_validate_parent)
	AccountID       *string
	AgentID         *string // set when Author=AGENT
	Author          Author
	Message         string
	CreatedAt       time.Time
}
