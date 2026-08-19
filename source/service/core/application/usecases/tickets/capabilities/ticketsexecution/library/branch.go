package library

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/execbranch"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output"
)

const (
	branchAuthorName  = "naoki[bot]"
	branchAuthorEmail = "naoki-bot@example.com"
	seedCommitMessage = "chore: open naoki execution branch"
)

// BranchName is the deterministic execution feature branch for one ticket.
func BranchName(ticketID string) string {
	return execbranch.Name(ticketID)
}

// BootstrapWorkspace clones cloneURL into the workspace mount. When branchName
// already exists on origin, the clone checks out that branch at its remote tip
// so later commits fast-forward on push. Otherwise it clones defaultBranch and
// creates a fresh local branchName.
func BootstrapWorkspace(ctx context.Context, env output.Environment, repoKey, defaultBranch, cloneURL, branchName, workspaceDir string) error {
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = agentlooptools.WorkspacePath
	}
	if err := clearWorkspaceMount(ctx, env, repoKey, ws); err != nil {
		return err
	}
	exists, err := remoteBranchExists(ctx, env, cloneURL, branchName)
	if err != nil {
		return fmt.Errorf("%s: probe branch %s: %w", repoKey, branchName, err)
	}

	cloneBranch := defaultBranch
	if exists {
		cloneBranch = branchName
	}

	cloneRes, err := env.Exec(ctx,
		[]string{"git", "clone", "--depth=1", "--branch", cloneBranch, cloneURL, ws},
		"/")
	if err != nil {
		return fmt.Errorf("%s: clone: %w", repoKey, err)
	}
	if cloneRes.ExitCode != 0 {
		return fmt.Errorf("%s: clone exit %d: %s",
			repoKey, cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr))
	}
	if exists {
		return nil
	}

	coRes, err := env.Exec(ctx,
		[]string{"git", "-C", ws, "checkout", "-b", branchName},
		ws)
	if err != nil {
		return fmt.Errorf("%s: checkout %s: %w", repoKey, branchName, err)
	}
	if coRes.ExitCode != 0 {
		return fmt.Errorf("%s: checkout %s exit %d: %s",
			repoKey, branchName, coRes.ExitCode, strings.TrimSpace(coRes.Stderr))
	}
	return nil
}

// MaterializeRemoteBranch force-pushes branchName to origin so a PR can open.
// When the remote branch is missing, seeds an empty commit so head ≠ base
// (GitHub rejects PRs with identical tips).
func MaterializeRemoteBranch(ctx context.Context, env output.Environment, repoKey, branchName, workspaceDir string) error {
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = agentlooptools.WorkspacePath
	}
	onRemote, err := originHasBranch(ctx, env, ws, branchName)
	if err != nil {
		return fmt.Errorf("%s: probe origin/%s: %w", repoKey, branchName, err)
	}
	if !onRemote {
		if err := emptyCommit(ctx, env, ws, seedCommitMessage); err != nil {
			return fmt.Errorf("%s: seed commit: %w", repoKey, err)
		}
	}
	push := []string{"git", "-C", ws, "push", "--force", "--set-upstream", "origin", "HEAD:" + branchName}
	res, err := env.Exec(ctx, push, ws)
	if err != nil {
		return fmt.Errorf("%s: push %s: %w", repoKey, branchName, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("%s: push %s exit %d: %s",
			repoKey, branchName, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// clearWorkspaceMount removes image-seeded content from an ephemeral workspace
// volume before git clone. Docker copies image layers into a fresh anonymous
// volume at the mount path (e.g. /workspace/repo from NAOKIFILE templates).
func clearWorkspaceMount(ctx context.Context, env output.Environment, repoKey, workspaceDir string) error {
	script := fmt.Sprintf(
		"rm -rf %s/* %s/.[!.]* %s/..?* 2>/dev/null || true",
		workspaceDir, workspaceDir, workspaceDir,
	)
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, "/")
	if err != nil {
		return fmt.Errorf("%s: clear workspace mount: %w", repoKey, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("%s: clear workspace mount exit %d: %s",
			repoKey, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func remoteBranchExists(ctx context.Context, env output.Environment, cloneURL, branchName string) (bool, error) {
	lsRes, err := env.Exec(ctx,
		[]string{"git", "ls-remote", "--heads", cloneURL, branchName},
		"/")
	if err != nil {
		return false, err
	}
	if lsRes.ExitCode != 0 {
		return false, fmt.Errorf("ls-remote exit %d: %s", lsRes.ExitCode, strings.TrimSpace(lsRes.Stderr))
	}
	return strings.TrimSpace(lsRes.Stdout) != "", nil
}

func originHasBranch(ctx context.Context, env output.Environment, ws, branchName string) (bool, error) {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", ws, "ls-remote", "--heads", "origin", branchName},
		ws)
	if err != nil {
		return false, err
	}
	if res.ExitCode != 0 {
		return false, fmt.Errorf("ls-remote origin exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

func emptyCommit(ctx context.Context, env output.Environment, ws, message string) error {
	res, err := env.Exec(ctx, []string{
		"git", "-C", ws,
		"-c", "user.name=" + branchAuthorName,
		"-c", "user.email=" + branchAuthorEmail,
		"commit", "--allow-empty", "-m", message,
	}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("commit exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}
