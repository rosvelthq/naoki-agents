package github

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/vcs"

	gh "github.com/google/go-github/v68/github"
)

func (p *Provider) CreateReview(ctx context.Context, owner, repo string, prNumber int, input vcs.CreateReviewInput) error {
	_, _, err := p.client.PullRequests.CreateReview(ctx, owner, repo, prNumber, &gh.PullRequestReviewRequest{
		Body:  gh.Ptr(input.Body),
		Event: gh.Ptr(githubReviewEvent(input.State)),
	})
	if err != nil {
		return fmt.Errorf("create review on PR #%d %s/%s: %w", prNumber, owner, repo, err)
	}
	return nil
}

// githubReviewEvent maps the domain ReviewState (what the review IS) to the
// GitHub API event name (what action to TAKE). GitHub's PullRequestReviewEvent
// uses verb forms: APPROVE, REQUEST_CHANGES, COMMENT.
func githubReviewEvent(state vcs.ReviewState) string {
	switch state {
	case vcs.ReviewStateApproved:
		return "APPROVE"
	case vcs.ReviewStateChangesRequested:
		return "REQUEST_CHANGES"
	case vcs.ReviewStateCommented:
		return "COMMENT"
	default:
		return string(state)
	}
}

func (p *Provider) ListReviews(ctx context.Context, owner, repo string, prNumber int) ([]vcs.Review, error) {
	reviews, _, err := p.client.PullRequests.ListReviews(ctx, owner, repo, prNumber, nil)
	if err != nil {
		return nil, fmt.Errorf("list reviews for PR #%d %s/%s: %w", prNumber, owner, repo, err)
	}
	result := make([]vcs.Review, len(reviews))
	for i, r := range reviews {
		result[i] = mapReview(r)
	}
	return result, nil
}

func (p *Provider) ReplyToReviewComment(ctx context.Context, owner, repo string, prNumber int, commentID int64, body string) error {
	_, _, err := p.client.PullRequests.CreateCommentInReplyTo(ctx, owner, repo, prNumber, body, commentID)
	if err != nil {
		return fmt.Errorf("reply to comment %d on PR #%d %s/%s: %w", commentID, prNumber, owner, repo, err)
	}
	return nil
}
