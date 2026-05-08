package output

import (
	"context"

	"naokiagents/service/core/domain/codereview"
)

// CodeReviewRepository persists the per-review audit rows produced by the
// CODE_REVIEW worker. The table is append-only; there is no Update method.
type CodeReviewRepository interface {
	// Create inserts one row and returns its generated UUID.
	Create(ctx context.Context, r codereview.Review) (string, error)

	// GetLatestForAttempt returns the most recent review for the given
	// attempt, or nil when none exists.
	GetLatestForAttempt(ctx context.Context, attemptID string) (*codereview.Review, error)
}
