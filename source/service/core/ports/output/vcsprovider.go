package output

import (
	"context"
	"errors"
	"io"

	"naokiagents/service/core/domain/vcs"
)

// ErrFileNotFound is returned by [VCSProvider.GetFileContent] when the
// requested path does not exist on the given ref. It is a normal,
// callable signal — agentic flows treat "no NAOKIFILE / no Dockerfile"
// as input, not an error.
var ErrFileNotFound = errors.New("vcs: file not found")

// ErrBranchAlreadyExists is returned by [VCSProvider.CreateBranch] when the ref
// is already present.
//
// It is a normal signal, not a failure: flows that create a deterministic branch
// name and then force-push it are retryable by design, and a first attempt that
// died after creating the ref must not poison every later attempt.
var ErrBranchAlreadyExists = errors.New("vcs: branch already exists")

// ListOpenPROpts filters open pull requests returned by [VCSProvider.ListOpenPullRequests].
type ListOpenPROpts struct {
	// HeadBranchPrefix, when non-empty, keeps only PRs whose head branch starts with this prefix.
	HeadBranchPrefix string
}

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
	GetPR(ctx context.Context, owner, repo string, prNumber int) (*vcs.PullRequest, error)
	CreatePR(ctx context.Context, owner, repo string, input vcs.CreatePRInput) (*vcs.PullRequest, error)
	UpdatePR(ctx context.Context, owner, repo string, prNumber int, input vcs.UpdatePRInput) error
	MergePR(ctx context.Context, owner, repo string, prNumber int, method vcs.MergeMethod) error
	ClosePR(ctx context.Context, owner, repo string, prNumber int) error
	ListOpenPullRequests(ctx context.Context, owner, repo string, opts ListOpenPROpts) ([]vcs.PullRequest, error)
	ListPRFiles(ctx context.Context, owner, repo string, prNumber int) ([]vcs.PRFile, error)

	// Reviews
	CreateReview(ctx context.Context, owner, repo string, prNumber int, input vcs.CreateReviewInput) error
	ListReviews(ctx context.Context, owner, repo string, prNumber int) ([]vcs.Review, error)
	ReplyToReviewComment(ctx context.Context, owner, repo string, prNumber int, commentID int64, body string) error

	// Issues
	//
	// There is no "post as user" path — sync flows do not need it.
	GetIssue(ctx context.Context, owner, repo string, number int) (*vcs.Issue, error)

	// Repository creation
	//
	// CreateRepository creates a repository under the installation account.
	// owner is the login of the account that owns the installation.
	CreateRepository(ctx context.Context, owner string, input vcs.CreateRepoInput) (*vcs.CreatedRepo, error)

	// Git transport
	//
	// InstallationCloneURL returns an HTTPS clone URL with a fresh installation
	// token embedded as basic-auth credentials. The URL is short-lived; callers
	// must not persist it and should redact it before logging.
	InstallationCloneURL(ctx context.Context, owner, repo string) (string, error)

	// Tree / file content
	//
	// ListTree returns the entries at path on ref (default branch when
	// ref==""). Recursive==true returns the full subtree; truncate
	// semantics follow the underlying provider (callers tolerant).
	ListTree(ctx context.Context, owner, repo, ref, path string, recursive bool) ([]vcs.TreeEntry, error)

	// GetFileContent returns the raw bytes of a single file at ref
	// (default branch when ref==""). Returns [ErrFileNotFound] when the
	// path is missing on that ref.
	GetFileContent(ctx context.Context, owner, repo, ref, path string) ([]byte, error)

	// TarballAt streams a snapshot of the repository at ref as a
	// gzipped-tar archive (the same shape providers expose for
	// "Download source"). The smoke orchestrator pipes the body
	// straight into the smoker's environment — no temp dir, no `.git`,
	// no working-tree state. Caller must Close the reader. ref==""
	// resolves to the default branch.
	TarballAt(ctx context.Context, owner, repo, ref string) (io.ReadCloser, error)
}
