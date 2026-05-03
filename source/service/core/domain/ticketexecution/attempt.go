package ticketexecution

import "time"

// Attempt is one row in `ticket_executions`. Loop-level only — per-repo
// branch / SHAs / diff / PR live on the sibling [WorkspaceOutcome].
//
// Created in StatusRunning at the start of process so the row exists if
// the worker crashes; apply (or the reaper) flips it to a terminal
// Status. Append-only otherwise.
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

// WorkspaceOutcome is one row in `ticket_execution_workspaces` — what an
// attempt produced for a single repo: the branch checked out, the SHAs
// before and after the loop, the captured diff, and (after publish) the
// PR opened against that repo.
//
// HeadSHA is always populated; an unchanged tree is encoded as
// HeadSHA == BaseSHA. PRNumber is set only after publish opens the PR
// for this workspace.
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
