package output

import (
	"context"

	"naokiagents/service/core/domain/vcs"
)

// VCSProvider performs outbound operations against a VCS platform.
// Each instance is scoped to a single authenticated installation.
type VCSProvider interface {
	// Branches
	GetDefaultBranch(ctx context.Context, owner, repo string) (string, error)
	CreateBranch(ctx context.Context, owner, repo, branchName, fromSHA string) error
	DeleteBranch(ctx context.Context, owner, repo, branchName string) error

	// Commits
	GetLatestCommit(ctx context.Context, owner, repo, branch string) (*vcs.Commit, error)

	// Pull Requests
	CreatePR(ctx context.Context, owner, repo string, input vcs.CreatePRInput) (*vcs.PullRequest, error)
	UpdatePR(ctx context.Context, owner, repo string, prNumber int, input vcs.UpdatePRInput) error
	MergePR(ctx context.Context, owner, repo string, prNumber int, method vcs.MergeMethod) error
	ClosePR(ctx context.Context, owner, repo string, prNumber int) error
	ListPRFiles(ctx context.Context, owner, repo string, prNumber int) ([]vcs.PRFile, error)

	// Reviews
	CreateReview(ctx context.Context, owner, repo string, prNumber int, input vcs.CreateReviewInput) error
	ListReviews(ctx context.Context, owner, repo string, prNumber int) ([]vcs.Review, error)
	ReplyToReviewComment(ctx context.Context, owner, repo string, prNumber int, commentID int64, body string) error

	// Issues
	//
	// CreateIssueComment always posts as the installation identity (the bot).
	// There is no "post as user" path — sync flows do not need it.
	GetIssue(ctx context.Context, owner, repo string, number int) (*vcs.Issue, error)
	ListIssueComments(ctx context.Context, owner, repo string, number int) ([]vcs.IssueComment, error)
	CreateIssueComment(ctx context.Context, owner, repo string, number int, body string) (*vcs.IssueComment, error)

	// Git transport
	//
	// InstallationCloneURL returns an HTTPS clone URL with a fresh installation
	// token embedded as basic-auth credentials. The URL is short-lived; callers
	// must not persist it and should redact it before logging.
	InstallationCloneURL(ctx context.Context, owner, repo string) (string, error)
}
