package vcs

import "time"

// ReviewState represents the outcome of a code review.
type ReviewState string

const (
	ReviewStateApproved         ReviewState = "APPROVED"
	ReviewStateChangesRequested ReviewState = "CHANGES_REQUESTED"
	ReviewStateCommented        ReviewState = "COMMENTED"
)

// Review represents a code review on a pull request.
type Review struct {
	ID        int64
	State     ReviewState
	Body      string
	Author    Identity
	CreatedAt time.Time
}

// CreateReviewInput contains the fields required to submit a code review.
type CreateReviewInput struct {
	State ReviewState
	Body  string
}
