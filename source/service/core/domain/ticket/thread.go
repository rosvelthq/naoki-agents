package ticket

import "time"

type ThreadType string

const (
	ThreadDiscussion ThreadType = "DISCUSSION"
	ThreadWorklog    ThreadType = "WORKLOG"
	ThreadReview     ThreadType = "REVIEW"
	ThreadSystem     ThreadType = "SYSTEM"
	ThreadChat       ThreadType = "CHAT"
)

type Thread struct {
	ID        string
	TicketID  string
	Type      ThreadType
	CreatedAt time.Time
}
