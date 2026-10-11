package output

import (
	"context"
	"time"
)

// NaokifilePromotion is the VCS publication record for one revision.
type NaokifilePromotion struct {
	ID                   string
	OrganizationID       string
	ProjectID            string
	RepositoryID         string
	RevisionID           string
	DocumentHash         string
	BaseBranch           string
	BaseCommitSHA        string
	HeadBranch           string
	CommitSHA            string
	Provider             string
	PullRequestNumber    *int64
	PullRequestURL       string
	State                string
	RequestedByAccountID string
	ErrorCode            string
	// ReviewTicketID links the IN_REVIEW ticket wrapping this promotion's pull
	// request. Empty until the ticket exists; it is what keeps a repeated
	// Publish from opening a second ticket for the same PR.
	ReviewTicketID string
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// NaokifilePromotionRepository persists idempotent VCS promotion attempts.
type NaokifilePromotionRepository interface {
	Create(ctx context.Context, promotion NaokifilePromotion) (*NaokifilePromotion, error)
	Get(ctx context.Context, organizationID, projectID, repositoryID, revisionID string) (*NaokifilePromotion, error)
	Upsert(ctx context.Context, promotion NaokifilePromotion) (*NaokifilePromotion, error)
}
