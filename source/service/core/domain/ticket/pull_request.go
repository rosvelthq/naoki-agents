package ticket

import "time"

// PullRequestState is the lifecycle of a persisted ticket pull request.
type PullRequestState string

const (
	PullRequestOpen   PullRequestState = "OPEN"
	PullRequestMerged PullRequestState = "MERGED"
	PullRequestClosed PullRequestState = "CLOSED"
)

// PullRequest is a VCS pull request opened for a ticket during EXECUTION
// publish. It carries the coordinates needed to act on the PR later (manual
// merge/publish, code review) without replaying the originating job payload.
type PullRequest struct {
	ID             string
	OrganizationID string
	TicketID       string
	InstallationID string
	RepoFullName   string
	PRNumber       int
	URL            string
	State          PullRequestState
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
