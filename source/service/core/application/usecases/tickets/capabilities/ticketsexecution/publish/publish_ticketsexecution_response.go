package publish

import (
	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse

	PRs                    []PublishedPR
	CommentID              string
	EnqueuedCodeReviewIDs  []string
	EnqueuedActionRunJobID string
	PostPublishBlocked     bool
	PostPublishNote        string
}

// PublishedPR records one PR opened (or pre-existing) for an outcome.
type PublishedPR struct {
	RepoKey        string
	Number         int
	URL            string
	InstallationID string
	OutcomeID      string
}
