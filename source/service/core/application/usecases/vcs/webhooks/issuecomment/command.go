package issuecommentevent

import (
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/domain/vcs"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Action         string // "created" | "edited" | "deleted"
	Provider       vcs.ProviderKind
	InstallationID string
	RepoFullName   string
	IssueNumber    int
	// IsPullRequest is true when the comment was made on a pull request
	// (not a plain issue). When true, IssueNumber is the PR number and
	// the use case will fetch the PR's head branch to resolve the ticket.
	IsPullRequest  bool
	CommentID      int64
	CommentBody    string
	CommenterLogin string
	CreatedAt      time.Time
	DeliveryID     string
}
