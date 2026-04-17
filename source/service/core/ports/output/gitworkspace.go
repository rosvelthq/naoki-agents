package output

import "context"

// GitWorkspace performs shell git operations against a local clone.
// It knows nothing about GitHub; credentials must be embedded in the
// clone URL or remote URL by the caller.
type GitWorkspace interface {
	// Clone shallow-clones a remote branch into destPath. cloneURL must
	// already contain credentials if the remote requires auth.
	Clone(ctx context.Context, cloneURL, branch, destPath string) error

	// Checkout creates and switches to a new branch from the current HEAD.
	Checkout(ctx context.Context, repoPath, newBranch string) error

	// StageAll runs `git add -A` in repoPath.
	StageAll(ctx context.Context, repoPath string) error

	// Commit creates a commit with the bot identity hardcoded in the adapter.
	// Returns the new HEAD SHA.
	Commit(ctx context.Context, repoPath, message string) (string, error)

	// Push pushes the branch to origin. Caller is responsible for setting the
	// remote URL with a fresh token before calling (see SetRemoteURL).
	Push(ctx context.Context, repoPath, branch string) error

	// SetRemoteURL rewrites origin's URL. Used to refresh the embedded token
	// before a push if the task ran long enough for the original to expire.
	SetRemoteURL(ctx context.Context, repoPath, newURL string) error

	// HasChanges reports whether the working tree has any modifications.
	HasChanges(ctx context.Context, repoPath string) (bool, error)
}
