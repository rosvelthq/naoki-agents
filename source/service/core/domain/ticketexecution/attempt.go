package ticketexecution

import "time"

// Attempt is one execution run (loop-level). Per-repo branch/SHAs/diff
// live on [WorkspaceOutcome].
//
// Durable persistence today: JSON inside tkt_events (Kind=EXECUTED), not
// a dedicated Postgres table.
type Attempt struct {
	ID             string
	TicketID       string
	JobID          string
	Status         Status
	IterationCount int
	TokensUsed     int
	CostUSD        float64
	StoppedReason  StoppedReason
	StartedAt      time.Time
	CompletedAt    *time.Time
}

// WorkspaceOutcome is the per-repo result of an attempt (branch, SHAs,
// diff). Stored alongside Attempt in the tkt_events EXECUTED payload.
type WorkspaceOutcome struct {
	ID           string
	AttemptID    string
	RepositoryID string
	BranchName   string
	BaseSHA      string
	HeadSHA      string
	PRNumber     *int
	Diff         string
	CreatedAt    time.Time
}

// HasDelta returns true when the workspace produced commits beyond
// BaseSHA. Same convention used by both push and publish.
func (o WorkspaceOutcome) HasDelta() bool {
	return o.HeadSHA != "" && o.HeadSHA != o.BaseSHA
}
