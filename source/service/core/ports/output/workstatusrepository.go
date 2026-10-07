package output

import (
	"context"
	"time"
)

// WorkStatusRepository reads what moved in the current organization: the
// tickets and sessions behind the assistant's status answers. Org-scoped like
// every repository (CurrentOrganization); nothing is stored for it — it is
// derived from tickets, their members and their threads.
type WorkStatusRepository interface {
	// RecentWork lists the tickets whose last activity (a change to the
	// ticket or a message in any of its threads) is at or after q.Since,
	// newest first.
	RecentWork(ctx context.Context, q WorkStatusQuery) ([]WorkStatusItem, error)
}

// WorkStatusQuery narrows RecentWork.
type WorkStatusQuery struct {
	Since time.Time
	// ProjectID limits to one project; empty means every project.
	ProjectID string
	// AccountID keeps only that person's work: tickets assigned to them,
	// created by them, or where they wrote since Since. Empty keeps all.
	AccountID string
	Limit     int
}

// WorkStatusItem is one ticket (or session) that moved.
type WorkStatusItem struct {
	TicketID    string
	Name        string
	Kind        string
	Status      string
	Substatus   string
	Agentic     string
	ProjectID   string
	ProjectName string
	// CreatorAccountID and MemberAccountIDs are the people of the ticket:
	// who opened it and who is on it (assignees and session participants).
	CreatorAccountID string
	MemberAccountIDs []string
	// ChatThreadID is the session's CHAT thread; empty on plain tickets.
	ChatThreadID   string
	LastActivityAt time.Time
	// AwaitingUser is set when the session's last turn stopped on a question
	// to the user that nobody has answered yet.
	AwaitingUser bool
}
