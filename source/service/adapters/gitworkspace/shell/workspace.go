package shell

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"naokiagents/service/core/ports/output"
)

// nonInteractiveEnv disables every interactive prompt path git might take
// when a credential is missing or expired. Without these, an expired
// installation token can make `git clone` / `git push` block on stdin until
// the context deadline fires — turning a recoverable auth error into a hang.
var nonInteractiveEnv = []string{
	"GIT_TERMINAL_PROMPT=0",
	"GIT_ASKPASS=",
	"SSH_ASKPASS=",
	"GCM_INTERACTIVE=never",
}

// Bot identity is baked into the adapter so every commit goes out as
// naoki[bot] regardless of what the caller does. Not relying on `git config`
// avoids leaks across concurrent workspaces.
const (
	botName  = "naoki[bot]"
	botEmail = "naoki[bot]@users.noreply.github.com"
)

var _ output.GitWorkspace = (*Workspace)(nil)

// Workspace is the shell-out implementation of output.GitWorkspace.
type Workspace struct{}

// New returns a ready-to-use Workspace. The caller is responsible for
// providing sandboxed paths to the methods — the adapter does not validate
// them.
func New() *Workspace {
	return &Workspace{}
}

// Clone shallow-clones the given branch into destPath.
func (w *Workspace) Clone(ctx context.Context, cloneURL, branch, destPath string) error {
	if cloneURL == "" || branch == "" || destPath == "" {
		return fmt.Errorf("clone: cloneURL, branch and destPath are required")
	}
	if _, err := w.run(ctx, "", "git", "clone", "--depth", "1", "--branch", branch, cloneURL, destPath); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}
	return nil
}

func (w *Workspace) Checkout(ctx context.Context, repoPath, newBranch string) error {
	if _, err := w.run(ctx, repoPath, "git", "checkout", "-b", newBranch); err != nil {
		return fmt.Errorf("git checkout: %w", err)
	}
	return nil
}

func (w *Workspace) StageAll(ctx context.Context, repoPath string) error {
	if _, err := w.run(ctx, repoPath, "git", "add", "-A"); err != nil {
		return fmt.Errorf("git add: %w", err)
	}
	return nil
}

// Commit creates a commit with the bot identity injected on the command line.
// Returns the new HEAD SHA.
func (w *Workspace) Commit(ctx context.Context, repoPath, message string) (string, error) {
	if message == "" {
		return "", fmt.Errorf("commit: message is required")
	}
	if _, err := w.run(ctx, repoPath, "git",
		"-c", "user.name="+botName,
		"-c", "user.email="+botEmail,
		"commit", "-m", message,
	); err != nil {
		return "", fmt.Errorf("git commit: %w", err)
	}
	out, err := w.run(ctx, repoPath, "git", "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return strings.TrimSpace(out), nil
}

func (w *Workspace) Push(ctx context.Context, repoPath, branch string) error {
	if _, err := w.run(ctx, repoPath, "git", "push", "-u", "origin", branch); err != nil {
		return fmt.Errorf("git push: %w", err)
	}
	return nil
}

func (w *Workspace) SetRemoteURL(ctx context.Context, repoPath, newURL string) error {
	if _, err := w.run(ctx, repoPath, "git", "remote", "set-url", "origin", newURL); err != nil {
		return fmt.Errorf("git remote set-url: %w", err)
	}
	return nil
}

// HasChanges reports whether `git status --porcelain` produces any output.
func (w *Workspace) HasChanges(ctx context.Context, repoPath string) (bool, error) {
	out, err := w.run(ctx, repoPath, "git", "status", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("git status: %w", err)
	}
	return strings.TrimSpace(out) != "", nil
}

// run executes `name args...` inside dir and returns combined output on
// success. Errors always pass through redactToken so a leaked clone URL in
// git's stderr cannot escape into logs or error chains.
func (w *Workspace) run(ctx context.Context, dir string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), nonInteractiveEnv...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s — %s", err, redactToken(buf.String()))
	}
	return buf.String(), nil
}
