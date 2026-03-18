package git

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"naokiagents/core/ports"
)

// Compile-time interface check.
var _ ports.WorkspaceManager = (*Manager)(nil)

// Manager implements ports.WorkspaceManager using git worktrees.
type Manager struct {
	repoPath     string
	worktreeBase string
	runner       ports.CommandRunner
}

// New creates a new workspace Manager. worktreeDir can be an absolute path
// or relative to repoPath.
func New(repoPath string, worktreeDir string, runner ports.CommandRunner) *Manager {
	base := worktreeDir
	if !filepath.IsAbs(base) {
		base = filepath.Join(repoPath, base)
	}
	return &Manager{repoPath: repoPath, worktreeBase: base, runner: runner}
}

func (m *Manager) worktreePath(issueID string) (string, error) {
	base := m.worktreeBase
	wtPath := filepath.Join(base, issueID)
	rel, err := filepath.Rel(base, wtPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("invalid issueID: path escapes worktree directory")
	}
	return wtPath, nil
}

func (m *Manager) CreateWorktree(ctx context.Context, issueID string, branchName string) (string, error) {
	wtPath, err := m.worktreePath(issueID)
	if err != nil {
		return "", err
	}

	// Clean up any stale worktree from a previous crashed run.
	m.runner.Run(ctx, m.repoPath, "git", "worktree", "remove", wtPath, "--force")
	m.runner.Run(ctx, m.repoPath, "git", "worktree", "prune")

	_, err = m.runner.Run(ctx, m.repoPath, "git", "worktree", "add", "-b", branchName, wtPath)
	if err != nil {
		// Branch may already exist from a previous run; reuse it.
		if strings.Contains(err.Error(), "already exists") {
			_, err = m.runner.Run(ctx, m.repoPath, "git", "worktree", "add", wtPath, branchName)
			if err != nil {
				return "", fmt.Errorf("create worktree with existing branch: %w", err)
			}
			return wtPath, nil
		}
		return "", fmt.Errorf("create worktree: %w", err)
	}
	return wtPath, nil
}

func (m *Manager) CleanupWorktree(ctx context.Context, issueID string) error {
	wtPath, err := m.worktreePath(issueID)
	if err != nil {
		return err
	}

	_, err = m.runner.Run(ctx, m.repoPath, "git", "worktree", "remove", wtPath, "--force")
	if err != nil {
		return fmt.Errorf("cleanup worktree: %w", err)
	}
	return nil
}

func (m *Manager) CommitChanges(ctx context.Context, workspacePath string, message string) error {
	if _, err := m.runner.Run(ctx, workspacePath, "git", "add", "-A"); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	_, err := m.runner.Run(ctx, workspacePath, "git", "commit", "-m", message)
	if err != nil {
		// Empty commit is not an error.
		if strings.Contains(err.Error(), "nothing to commit") {
			return nil
		}
		return fmt.Errorf("git commit: %w", err)
	}
	return nil
}

func (m *Manager) CreatePR(ctx context.Context, workspacePath string, title string, body string) (string, error) {
	if _, err := m.runner.Run(ctx, workspacePath, "git", "push", "-u", "origin", "HEAD"); err != nil {
		return "", fmt.Errorf("git push: %w", err)
	}

	prURL, err := m.runner.Run(ctx, workspacePath, "gh", "pr", "create", "--title", title, "--body", body)
	if err != nil {
		return "", fmt.Errorf("create pr: %w", err)
	}
	return prURL, nil
}
