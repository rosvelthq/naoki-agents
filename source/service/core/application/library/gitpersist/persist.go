// Package gitpersist commits and force-pushes workspace changes so ephemeral
// environments do not silently drop agent work.
package gitpersist

import (
	"context"
	"fmt"
	"strings"
	"time"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output"
)

const (
	authorName  = "naoki[bot]"
	authorEmail = "naoki-bot@example.com"

	DefaultSessionMessage   = "chore: auto-persist session work"
	DefaultEmergencyMessage = "chore: emergency persist before environment teardown"
)

// Options controls commit message and push behavior.
type Options struct {
	// Message is used when creating a commit for a dirty tree.
	Message string
	// Force uses git push --force (not --force-with-lease). Rejects lose work
	// when the environment is about to disappear.
	Force bool
}

// Result summarizes what Persist did.
type Result struct {
	Repo       bool
	Dirty      bool
	Committed  bool
	Pushed     bool
	Branch     string
	HeadSHA    string
	Skipped    string // human reason when nothing was required
	PushStderr string
}

// Persist commits dirty changes (if any) and force-pushes the current branch.
// No-ops when /workspace is not a git repo or the tree is clean and in sync.
// Never force-pushes main/master: moves work onto naoki/emergency-persist/<ts>.
func Persist(ctx context.Context, env output.Environment, opt Options) (Result, error) {
	if env == nil {
		return Result{}, fmt.Errorf("gitpersist: environment is nil")
	}
	ws := agentlooptools.WorkspacePath
	msg := strings.TrimSpace(opt.Message)
	if msg == "" {
		msg = DefaultSessionMessage
	}

	if !isGitRepo(ctx, env, ws) {
		return Result{Skipped: "not a git repository"}, nil
	}

	branch, err := currentBranch(ctx, env, ws)
	if err != nil {
		return Result{Repo: true}, err
	}
	out := Result{Repo: true, Branch: branch}

	dirty, sample, err := dirtySample(ctx, env, ws)
	if err != nil {
		return out, err
	}
	out.Dirty = dirty

	// On a protected branch with a clean tree, skip before creating an emergency
	// branch — otherwise needsPush sees no upstream and force-pushes empty noise.
	if isProtectedBranch(branch) && !dirty {
		out.Skipped = "working tree clean on protected branch"
		if sha, herr := headSHA(ctx, env, ws); herr == nil {
			out.HeadSHA = sha
		}
		return out, nil
	}

	if isProtectedBranch(branch) {
		pushBranch := fmt.Sprintf("naoki/emergency-persist/%d", time.Now().Unix())
		if err := checkoutNewBranch(ctx, env, ws, pushBranch); err != nil {
			return out, err
		}
		out.Branch = pushBranch
	}

	if dirty {
		if err := gitAddAll(ctx, env, ws); err != nil {
			return out, err
		}
		if err := gitCommit(ctx, env, ws, msg); err != nil {
			return out, err
		}
		out.Committed = true
	}

	ahead, err := needsPush(ctx, env, ws)
	if err != nil {
		return out, err
	}
	if !out.Committed && !ahead {
		out.Skipped = "working tree clean and in sync"
		if sha, herr := headSHA(ctx, env, ws); herr == nil {
			out.HeadSHA = sha
		}
		return out, nil
	}

	if err := gitPush(ctx, env, ws, out.Branch, opt.Force); err != nil {
		out.PushStderr = err.Error()
		return out, err
	}
	out.Pushed = true
	if sha, herr := headSHA(ctx, env, ws); herr == nil {
		out.HeadSHA = sha
	}
	if dirty && sample != "" && !out.Committed {
		_ = sample
	}
	return out, nil
}

// PersistContainer runs Persist against a container id via EnvironmentsProvider.
func PersistContainer(ctx context.Context, provider output.EnvironmentsProvider, containerID string, opt Options) (Result, error) {
	if provider == nil {
		return Result{}, fmt.Errorf("gitpersist: provider is nil")
	}
	if strings.TrimSpace(containerID) == "" {
		return Result{}, fmt.Errorf("gitpersist: container id is required")
	}
	return Persist(ctx, &containerEnvironment{provider: provider, id: containerID}, opt)
}

type containerEnvironment struct {
	provider output.EnvironmentsProvider
	id       string
}

func (c *containerEnvironment) Name() string { return c.id }
func (c *containerEnvironment) Config() output.EnvironmentConfig {
	return output.EnvironmentConfig{WorkingDir: agentlooptools.WorkspacePath, NetworkMode: output.NetworkBridge}
}
func (c *containerEnvironment) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (c *containerEnvironment) Disconnect() error                 { return nil }
func (c *containerEnvironment) Exec(ctx context.Context, command []string, workdir string) (output.ExecResult, error) {
	return c.provider.ExecContainer(ctx, c.id, command, workdir)
}

func isGitRepo(ctx context.Context, env output.Environment, ws string) bool {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--is-inside-work-tree"}, ws)
	return err == nil && res.ExitCode == 0 && strings.TrimSpace(res.Stdout) == "true"
}

func currentBranch(ctx context.Context, env output.Environment, ws string) (string, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--abbrev-ref", "HEAD"}, ws)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("git branch: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}

func dirtySample(ctx context.Context, env output.Environment, ws string) (bool, string, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "status", "--porcelain"}, ws)
	if err != nil {
		return false, "", err
	}
	if res.ExitCode != 0 {
		return false, "", fmt.Errorf("git status: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return false, "", nil
	}
	const capBytes = 2048
	if len(out) > capBytes {
		out = out[:capBytes] + "\n... (truncated)"
	}
	return true, out, nil
}

func needsPush(ctx context.Context, env output.Environment, ws string) (bool, error) {
	up, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"}, ws)
	if err != nil {
		return false, err
	}
	if up.ExitCode != 0 {
		// No upstream — push if we have any commit (always after a local commit).
		return true, nil
	}
	ahead, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-list", "--count", "@{u}..HEAD"}, ws)
	if err != nil {
		return false, err
	}
	if ahead.ExitCode != 0 {
		return true, nil
	}
	return strings.TrimSpace(ahead.Stdout) != "0", nil
}

func isProtectedBranch(branch string) bool {
	switch strings.ToLower(strings.TrimSpace(branch)) {
	case "main", "master":
		return true
	default:
		return false
	}
}

func checkoutNewBranch(ctx context.Context, env output.Environment, ws, branch string) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "checkout", "-B", branch}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git checkout -B %s: exit %d: %s", branch, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func gitAddAll(ctx context.Context, env output.Environment, ws string) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "add", "-A"}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git add: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func gitCommit(ctx context.Context, env output.Environment, ws, message string) error {
	res, err := env.Exec(ctx, []string{
		"git", "-C", ws,
		"-c", "user.name=" + authorName,
		"-c", "user.email=" + authorEmail,
		"commit", "-m", message,
	}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git commit: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func gitPush(ctx context.Context, env output.Environment, ws, branch string, force bool) error {
	args := []string{"git", "-C", ws, "push", "--set-upstream", "origin", "HEAD:" + branch}
	if force {
		// Insert --force after push.
		args = []string{"git", "-C", ws, "push", "--force", "--set-upstream", "origin", "HEAD:" + branch}
	}
	res, err := env.Exec(ctx, args, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		errText := strings.TrimSpace(res.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(res.Stdout)
		}
		return fmt.Errorf("git push: exit %d: %s", res.ExitCode, errText)
	}
	return nil
}

func headSHA(ctx context.Context, env output.Environment, ws string) (string, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "HEAD"}, ws)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}
