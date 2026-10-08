// Package gitpersist commits and force-pushes workspace changes so ephemeral
// environments do not silently drop agent work.
package gitpersist

import (
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"strings"
	"time"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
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
	// Force uses git push --force-with-lease so persistence cannot overwrite
	// work pushed after this workspace fetched its branch.
	Force bool
	// RefreshRemoteURL, when set, is called immediately before push to mint a
	// fresh HTTPS clone URL (installation token). Tokens embedded at boot expire
	// in ~1h; without this, long sessions commit locally but fail to push.
	RefreshRemoteURL func(ctx context.Context) (cloneURL string, err error)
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

// NeedsPersist reports whether the workspace has a dirty tree or commits ahead
// of upstream (including missing upstream). Not a repo → needed=false.
func NeedsPersist(ctx context.Context, env unit.Executor) (needed bool, detail string, err error) {
	if env == nil {
		return false, "", fmt.Errorf("gitpersist: environment is nil")
	}
	snap, err := inspect(ctx, env, agentlooptools.WorkspacePath)
	if err != nil {
		return false, "", err
	}
	if !snap.repo {
		return false, "not a git repository", nil
	}
	if snap.dirty {
		return true, "working tree is dirty", nil
	}
	if snap.ahead {
		return true, "branch has unpushed commits", nil
	}
	return false, "working tree clean and in sync", nil
}

// Persist commits dirty changes (if any) and force-pushes the current branch.
// No-ops when /workspace is not a git repo or the tree is clean and in sync.
// Never force-pushes main/master: moves work onto naoki/emergency-persist/<ts>.
func Persist(ctx context.Context, env unit.Executor, opt Options) (Result, error) {
	if env == nil {
		return Result{}, fmt.Errorf("gitpersist: environment is nil")
	}
	ws := agentlooptools.WorkspacePath
	msg := strings.TrimSpace(opt.Message)
	if msg == "" {
		msg = DefaultSessionMessage
	}

	snap, err := inspect(ctx, env, ws)
	if err != nil {
		return Result{}, err
	}
	if !snap.repo {
		return Result{Skipped: "not a git repository"}, nil
	}

	branch := snap.branch
	out := Result{Repo: true, Branch: branch, Dirty: snap.dirty, HeadSHA: snap.headSHA}
	dirty := snap.dirty

	// On a protected branch with a clean tree, skip before creating an emergency
	// branch — otherwise the push below sees no upstream and pushes empty noise.
	if isProtectedBranch(branch) && !dirty {
		out.Skipped = "working tree clean on protected branch"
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
		statusRes, serr := env.Exec(ctx, []string{"git", "-C", ws, "status", "--porcelain"}, ws)
		if serr != nil {
			return out, serr
		}
		if statusRes.ExitCode != 0 {
			return out, fmt.Errorf("git status: exit %d: %s", statusRes.ExitCode, strings.TrimSpace(statusRes.Stderr))
		}
		if secrets := FindSecretPaths(PorcelainPaths(statusRes.Stdout)); len(secrets) > 0 {
			out.Skipped = fmt.Sprintf("refusing secret-like paths: %s", strings.Join(secrets, ", "))
			return out, nil
		}
		// Never ship a .gitignore that ignores .naoki/ — strip poison lines first.
		if _, err := scrubProtectedGitignore(ctx, env, ws); err != nil {
			return out, err
		}
		if err := gitAddAll(ctx, env, ws); err != nil {
			return out, err
		}
		if err := gitCommit(ctx, env, ws, msg); err != nil {
			return out, err
		}
		out.Committed = true
	}

	if !out.Committed && !snap.ahead {
		out.Skipped = "working tree clean and in sync"
		return out, nil
	}

	if err := refreshOrigin(ctx, env, ws, opt); err != nil {
		out.PushStderr = err.Error()
		return out, err
	}
	if opt.Force && !isEmergencyPersistBranch(out.Branch) {
		if err := catchUpOriginBranch(ctx, env, ws, out.Branch); err != nil {
			out.PushStderr = err.Error()
			return out, err
		}
	}
	if err := gitPush(ctx, env, ws, out.Branch, opt.Force); err != nil {
		out.PushStderr = err.Error()
		return out, err
	}
	out.Pushed = true
	if sha, herr := headSHA(ctx, env, ws); herr == nil {
		out.HeadSHA = sha
	}
	return out, nil
}

// PersistContainer and its containerEnvironment shim were here. The shim wrapped a
// pod.Operator and a container id into a fake pod.Pod so it could reach Persist —
// with a Status() hardcoded to ACTIVE and a Spec() that was two constants, both
// fictions nobody read. Persist has always taken an executor, so the caller binds
// its own ref and calls Persist directly.

// snapshot is everything Persist needs to read before deciding what to do.
type snapshot struct {
	repo    bool
	branch  string
	dirty   bool
	ahead   bool
	headSHA string
}

// inspectScript reads repo state in one shot. Each Exec is a separate ECS Exec
// session against the container, which costs seconds; teardown blocks on this, so
// five round trips to learn "nothing to persist" is most of the wait. Missing
// upstream counts as ahead, matching push-if-we-have-any-commit.
const inspectScript = `
git -C %[1]s rev-parse --is-inside-work-tree >/dev/null 2>&1 || { echo REPO=false; exit 0; }
echo REPO=true
echo "BRANCH=$(git -C %[1]s rev-parse --abbrev-ref HEAD 2>/dev/null)"
echo "HEAD=$(git -C %[1]s rev-parse HEAD 2>/dev/null)"
if [ -n "$(git -C %[1]s status --porcelain 2>/dev/null)" ]; then echo DIRTY=true; else echo DIRTY=false; fi
if git -C %[1]s rev-parse --abbrev-ref --symbolic-full-name @{u} >/dev/null 2>&1; then
  if [ "$(git -C %[1]s rev-list --count @{u}..HEAD 2>/dev/null)" = "0" ]; then echo AHEAD=false; else echo AHEAD=true; fi
else
  echo AHEAD=true
fi
`

func inspect(ctx context.Context, env unit.Executor, ws string) (snapshot, error) {
	res, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf(inspectScript, ws)}, ws)
	if err != nil {
		return snapshot{}, err
	}
	if res.ExitCode != 0 {
		return snapshot{}, fmt.Errorf("git inspect: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}

	var snap snapshot
	for _, line := range strings.Split(res.Stdout, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		switch key {
		case "REPO":
			snap.repo = value == "true"
		case "BRANCH":
			snap.branch = value
		case "HEAD":
			snap.headSHA = value
		case "DIRTY":
			snap.dirty = value == "true"
		case "AHEAD":
			snap.ahead = value == "true"
		}
	}
	return snap, nil
}

func isProtectedBranch(branch string) bool {
	switch strings.ToLower(strings.TrimSpace(branch)) {
	case "main", "master":
		return true
	default:
		return false
	}
}

func isEmergencyPersistBranch(branch string) bool {
	return strings.HasPrefix(strings.TrimSpace(branch), "naoki/emergency-persist/")
}

// catchUpOriginBranch merges origin/<branch> when the remote moved since this
// workspace last fetched, so --force-with-lease can succeed without blind force.
func catchUpOriginBranch(ctx context.Context, env unit.Executor, ws, branch string) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "fetch", "origin", branch}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		if !remoteRefExists(ctx, env, ws, "origin/"+branch) {
			return nil
		}
		errText := strings.TrimSpace(res.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(res.Stdout)
		}
		return fmt.Errorf("git fetch origin %s: exit %d: %s", branch, res.ExitCode, errText)
	}

	remoteRef := "origin/" + branch
	if !remoteRefExists(ctx, env, ws, remoteRef) {
		return nil
	}

	ancRes, err := env.Exec(ctx, []string{"git", "-C", ws, "merge-base", "--is-ancestor", remoteRef, "HEAD"}, ws)
	if err != nil {
		return err
	}
	if ancRes.ExitCode == 0 {
		return nil
	}

	mergeRes, err := env.Exec(ctx, []string{
		"git", "-C", ws,
		"-c", "user.name=" + authorName,
		"-c", "user.email=" + authorEmail,
		"merge", "--no-edit", remoteRef,
	}, ws)
	if err != nil {
		return err
	}
	if mergeRes.ExitCode == 0 {
		return nil
	}

	paths := mergeConflictPaths(ctx, env, ws)
	_, _ = env.Exec(ctx, []string{"git", "-C", ws, "merge", "--abort"}, ws)
	return fmt.Errorf("remote branch %s has changes that conflict with this turn's work (%s)", branch, strings.Join(paths, ", "))
}

func remoteRefExists(ctx context.Context, env unit.Executor, ws, ref string) bool {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--verify", ref}, ws)
	return err == nil && res.ExitCode == 0
}

func mergeConflictPaths(ctx context.Context, env unit.Executor, ws string) []string {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "diff", "--name-only", "--diff-filter=U"}, ws)
	if err != nil || res.ExitCode != 0 {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

func checkoutNewBranch(ctx context.Context, env unit.Executor, ws, branch string) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "checkout", "-B", branch}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git checkout -B %s: exit %d: %s", branch, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func gitAddAll(ctx context.Context, env unit.Executor, ws string) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "add", "-A"}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git add: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// scrubProtectedGitignore removes .gitignore lines that would hide .naoki/.
func scrubProtectedGitignore(ctx context.Context, env unit.Executor, ws string) ([]string, error) {
	gi := path.Join(ws, ".gitignore")
	res, err := env.Exec(ctx, []string{"cat", gi}, ws)
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		// Missing .gitignore is fine.
		return nil, nil
	}
	cleaned, removed := StripProtectedIgnoreLines(res.Stdout)
	if len(removed) == 0 {
		return nil, nil
	}
	enc := base64.StdEncoding.EncodeToString([]byte(cleaned))
	quoted := strings.ReplaceAll(gi, "'", "'\\''")
	script := fmt.Sprintf("printf '%%s' '%s' | base64 -d > '%s'", enc, quoted)
	wres, werr := env.Exec(ctx, []string{"sh", "-c", script}, ws)
	if werr != nil {
		return nil, werr
	}
	if wres.ExitCode != 0 {
		return nil, fmt.Errorf("write .gitignore: exit %d: %s", wres.ExitCode, strings.TrimSpace(wres.Stderr))
	}
	return removed, nil
}

func gitCommit(ctx context.Context, env unit.Executor, ws, message string) error {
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

func gitPush(ctx context.Context, env unit.Executor, ws, branch string, force bool) error {
	args := []string{"git", "-C", ws, "push", "--set-upstream", "origin", "HEAD:" + branch}
	if force {
		args = []string{"git", "-C", ws, "push", "--force-with-lease", "--set-upstream", "origin", "HEAD:" + branch}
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

func headSHA(ctx context.Context, env unit.Executor, ws string) (string, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "HEAD"}, ws)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}
