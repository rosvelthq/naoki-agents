package output

import "context"

type WorkspaceManager interface {
	CreateWorktree(ctx context.Context, issueID string, branchName string, baseBranch string) (workspacePath string, err error)
	CleanupWorktree(ctx context.Context, issueID string) error
	CreatePR(ctx context.Context, workspacePath string, title string, body string, baseBranch string) (prURL string, err error)
	CommitChanges(ctx context.Context, workspacePath string, message string) error
}
