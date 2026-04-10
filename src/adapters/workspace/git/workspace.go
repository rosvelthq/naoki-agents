package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.WorkspaceManager = (*Manager)(nil)

// Manager implements output.WorkspaceManager using git worktrees.
type Manager struct {
	repoPath     string
	worktreeBase string
	runner       output.CommandRunner
}

// New creates a new workspace Manager. worktreeDir can be an absolute path
// or relative to repoPath.
func New(repoPath string, worktreeDir string, runner output.CommandRunner) *Manager {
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

func (m *Manager) CreateWorktree(ctx context.Context, issueID string, branchName string, baseBranch string) (string, error) {
	wtPath, err := m.worktreePath(issueID)
	if err != nil {
		return "", err
	}

	// 1. Fetch the base branch (required — must succeed).
	if _, err := m.runner.Run(ctx, m.repoPath, "git", "fetch", "origin", baseBranch); err != nil {
		return "", fmt.Errorf("fetch origin %s: %w", baseBranch, err)
	}

	// 2. Fetch the feature branch (best-effort — may not exist on remote yet).
	m.runner.Run(ctx, m.repoPath, "git", "fetch", "origin", branchName)

	// 3. Clean up any stale local worktree from a previous run.
	//    Only remove THIS worktree — never prune globally, as other jobs may
	//    have active worktrees running in parallel.
	m.runner.Run(ctx, m.repoPath, "git", "worktree", "remove", wtPath, "--force")

	// 4. Delete the local branch so worktree add -b doesn't conflict.
	//    The local branch is transient agent state; the remote is the source of truth.
	m.runner.Run(ctx, m.repoPath, "git", "branch", "-D", branchName)

	// 5. Check if the branch exists on the remote (via the tracking ref we just fetched).
	_, revErr := m.runner.Run(ctx, m.repoPath, "git", "rev-parse", "--verify", "refs/remotes/origin/"+branchName)
	remoteBranchExists := revErr == nil

	// 6. Create the worktree:
	//    - If remote branch exists: continue from its tip (preserves prior work/PR).
	//    - If not: start fresh from baseBranch.
	startPoint := "origin/" + baseBranch
	if remoteBranchExists {
		startPoint = "origin/" + branchName
	}

	_, err = m.runner.Run(ctx, m.repoPath, "git", "worktree", "add", "-b", branchName, wtPath, startPoint)
	if err != nil {
		return "", fmt.Errorf("create worktree from %s: %w", startPoint, err)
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

// excludedDirs are directories that must never be committed, regardless of
// whether the agent created a .gitignore. If any of these exist and are not
// already ignored, they are removed from the index before committing.
var excludedDirs = []string{
	"node_modules",
	".next",
	"__pycache__",
	".venv",
	"venv",
	"vendor",
	"dist",
	"build",
	".turbo",
	".nuxt",
	".output",
	"target",
}

func (m *Manager) CommitChanges(ctx context.Context, workspacePath string, message string) error {
	m.ensureGitignore(workspacePath)

	if _, err := m.runner.Run(ctx, workspacePath, "git", "add", "-A"); err != nil {
		return fmt.Errorf("git add: %w", err)
	}

	// Remove excluded directories from the index in case .gitignore was
	// created after the files were already staged by the agent.
	for _, dir := range excludedDirs {
		dirPath := filepath.Join(workspacePath, dir)
		if info, err := os.Stat(dirPath); err == nil && info.IsDir() {
			m.runner.Run(ctx, workspacePath, "git", "rm", "-r", "--cached", "--quiet", dir)
		}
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

// ensureGitignore appends essential exclusion rules to .gitignore if the file
// doesn't already contain them. If the agent never created one, it creates a
// minimal .gitignore so git add -A won't stage dependency directories.
func (m *Manager) ensureGitignore(workspacePath string) {
	gitignorePath := filepath.Join(workspacePath, ".gitignore")
	existing, _ := os.ReadFile(gitignorePath)
	content := string(existing)

	var missing []string
	for _, dir := range excludedDirs {
		pattern := dir + "/"
		if !strings.Contains(content, pattern) && !strings.Contains(content, dir+"\n") {
			missing = append(missing, pattern)
		}
	}

	if len(missing) == 0 {
		return
	}

	f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()

	if len(existing) > 0 && !strings.HasSuffix(content, "\n") {
		f.WriteString("\n")
	}
	f.WriteString("# Auto-added by naoki\n")
	for _, pattern := range missing {
		f.WriteString(pattern + "\n")
	}
}

func (m *Manager) CreatePR(ctx context.Context, workspacePath string, title string, body string, baseBranch string) (string, error) {
	// Push the branch. Since CreateWorktree starts from the remote branch tip
	// (or a fresh base), this is always a fast-forward — no force flags needed.
	if _, err := m.runner.Run(ctx, workspacePath, "git", "push", "-u", "origin", "HEAD"); err != nil {
		return "", fmt.Errorf("git push: %w", err)
	}

	// Check if a PR already exists for this branch before trying to create one.
	existingURL, err := m.runner.Run(ctx, workspacePath, "gh", "pr", "view", "--json", "url", "-q", ".url")
	if err == nil && strings.TrimSpace(existingURL) != "" {
		// PR exists — update its title and body instead of creating a new one.
		m.runner.Run(ctx, workspacePath, "gh", "pr", "edit", "--title", title, "--body", body)
		return strings.TrimSpace(existingURL), nil
	}

	// No existing PR — create one.
	prURL, err := m.runner.Run(ctx, workspacePath, "gh", "pr", "create", "--title", title, "--body", body, "--base", baseBranch)
	if err != nil {
		return "", fmt.Errorf("create pr: %w", err)
	}
	return strings.TrimSpace(prURL), nil
}
