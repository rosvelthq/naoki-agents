package persist

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"

	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const (
	authorName  = "naoki[bot]"
	authorEmail = "naoki-bot@example.com"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env output.Environment, raw json.RawMessage) (core.Result, error) {
	return run(ctx, env, raw, false, nil)
}

// RunAllowingProtectedIgnore is for the persist sub-agent after an explicit
// edit_gitignore confirm — not exposed as a tool argument.
func RunAllowingProtectedIgnore(ctx context.Context, env output.Environment, raw json.RawMessage) (core.Result, error) {
	return run(ctx, env, raw, true, nil)
}

// RunWithRemoteRefresh is Run plus a pre-push origin URL refresh (fresh install token).
func RunWithRemoteRefresh(
	ctx context.Context,
	env output.Environment,
	raw json.RawMessage,
	refreshRemoteURL func(context.Context) (string, error),
) (core.Result, error) {
	return run(ctx, env, raw, false, refreshRemoteURL)
}

// RunAllowingProtectedIgnoreWithRemoteRefresh is RunAllowingProtectedIgnore plus pre-push refresh.
func RunAllowingProtectedIgnoreWithRemoteRefresh(
	ctx context.Context,
	env output.Environment,
	raw json.RawMessage,
	refreshRemoteURL func(context.Context) (string, error),
) (core.Result, error) {
	return run(ctx, env, raw, true, refreshRemoteURL)
}

func run(
	ctx context.Context,
	env output.Environment,
	raw json.RawMessage,
	allowProtectedIgnore bool,
	refreshRemoteURL func(context.Context) (string, error),
) (core.Result, error) {
	var a struct {
		Message string   `json:"message"`
		Paths   []string `json:"paths"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Message) == "" {
		return core.Feedback("%s: message is required", Name)
	}

	ws := core.WorkspacePath
	snap, err := inspect(ctx, env, ws)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s inspect: %w", Name, err)
	}
	if !snap.repo {
		return core.Feedback("%s: not a git repository", Name)
	}

	statusRes, err := env.Exec(ctx,
		[]string{"git", "-C", ws, "status", "--porcelain"}, ws)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s status: %w", Name, err)
	}
	if statusRes.ExitCode != 0 {
		return core.Feedback("%s: git status exit %d: %s", Name, statusRes.ExitCode, strings.TrimSpace(statusRes.Stderr))
	}

	dirtyPaths := porcelainPaths(statusRes.Stdout)
	if len(dirtyPaths) == 0 && !snap.ahead {
		return core.Result{Content: fmt.Sprintf(
			"nothing to persist: working tree clean and in sync\nbranch %s head %s\n",
			snap.branch, snap.headSHA,
		)}, nil
	}

	if secrets := findSecretPaths(dirtyPaths); len(secrets) > 0 {
		return core.Feedback("%s: refusing to persist secret-like paths: %s\nRemove or ignore them, then retry.",
			Name, strings.Join(secrets, ", "))
	}

	if !allowProtectedIgnore {
		if msg, perr := refuseProtectedGitignoreDelta(ctx, env, ws); perr != nil {
			return core.Result{}, fmt.Errorf("%s protected-ignore check: %w", Name, perr)
		} else if msg != "" {
			return core.Feedback("%s", msg)
		}
	}

	var ignored []string
	if junk := findJunkDirs(dirtyPaths); len(junk) > 0 {
		added, gerr := appendGitignore(ctx, env, ws, junk)
		if gerr != nil {
			return core.Feedback("%s: could not update .gitignore for junk dirs (%v): %v", Name, junk, gerr)
		}
		ignored = added
		// Drop tracked junk from the index so gitignore takes effect on restatus/add.
		for _, j := range junk {
			dir := strings.TrimSuffix(j, "/")
			rmRes, rmErr := env.Exec(ctx,
				[]string{"git", "-C", ws, "rm", "-r", "--cached", "--ignore-unmatch", dir}, ws)
			if rmErr != nil {
				return core.Result{}, fmt.Errorf("%s rm --cached %s: %w", Name, dir, rmErr)
			}
			if rmRes.ExitCode != 0 {
				return core.Feedback("%s: git rm --cached %s exit %d: %s",
					Name, dir, rmRes.ExitCode, strings.TrimSpace(rmRes.Stderr))
			}
		}
		statusRes, err = env.Exec(ctx,
			[]string{"git", "-C", ws, "status", "--porcelain"}, ws)
		if err != nil {
			return core.Result{}, fmt.Errorf("%s status after gitignore: %w", Name, err)
		}
		dirtyPaths = porcelainPaths(statusRes.Stdout)
		if secrets := findSecretPaths(dirtyPaths); len(secrets) > 0 {
			return core.Feedback("%s: refusing to persist secret-like paths: %s",
				Name, strings.Join(secrets, ", "))
		}
		if !allowProtectedIgnore {
			if msg, perr := refuseProtectedGitignoreDelta(ctx, env, ws); perr != nil {
				return core.Result{}, fmt.Errorf("%s protected-ignore check: %w", Name, perr)
			} else if msg != "" {
				return core.Feedback("%s", msg)
			}
		}
	}

	// After gates: nothing left to commit and not ahead → stop before branch moves/push.
	if len(dirtyPaths) == 0 && strings.TrimSpace(statusRes.Stdout) == "" && !snap.ahead {
		return core.Result{Content: fmt.Sprintf(
			"nothing to persist after gates\nbranch %s head %s\nignored: %v\n",
			snap.branch, snap.headSHA, ignored,
		)}, nil
	}

	stagePaths := a.Paths
	if len(stagePaths) > 0 {
		var filtered []string
		for _, p := range stagePaths {
			if pathHasJunkSeg(p) {
				continue
			}
			filtered = append(filtered, p)
		}
		stagePaths = filtered
		if len(stagePaths) == 0 && !snap.ahead {
			return core.Result{Content: fmt.Sprintf(
				"nothing to persist after gates\nbranch %s head %s\nignored: %v\n",
				snap.branch, snap.headSHA, ignored,
			)}, nil
		}
	}

	willStage := len(dirtyPaths) > 0 || strings.TrimSpace(statusRes.Stdout) != ""
	if len(a.Paths) > 0 {
		willStage = len(stagePaths) > 0
	}
	if !willStage && !snap.ahead {
		return core.Result{Content: fmt.Sprintf(
			"nothing to persist after gates\nbranch %s head %s\nignored: %v\n",
			snap.branch, snap.headSHA, ignored,
		)}, nil
	}

	branch := snap.branch
	if isProtectedBranch(branch) {
		pushBranch := fmt.Sprintf("naoki/emergency-persist/%d", time.Now().Unix())
		if err := checkoutNewBranch(ctx, env, ws, pushBranch); err != nil {
			return core.Feedback("%s: on protected branch %s and could not move to %s: %v",
				Name, branch, pushBranch, err)
		}
		branch = pushBranch
	}

	committed := false
	if willStage {
		addCmd := []string{"git", "-C", ws, "add"}
		if len(a.Paths) > 0 {
			addCmd = append(addCmd, "--")
			addCmd = append(addCmd, stagePaths...)
		} else {
			addCmd = append(addCmd, "-A")
		}
		addRes, err := env.Exec(ctx, addCmd, ws)
		if err != nil {
			return core.Result{}, fmt.Errorf("%s add: %w", Name, err)
		}
		if addRes.ExitCode != 0 {
			return core.Feedback("%s: git add exit %d: %s", Name, addRes.ExitCode, strings.TrimSpace(addRes.Stderr))
		}

		commitCmd := []string{
			"git", "-C", ws,
			"-c", "user.name=" + authorName,
			"-c", "user.email=" + authorEmail,
			"commit", "-m", a.Message,
		}
		commitRes, err := env.Exec(ctx, commitCmd, ws)
		if err != nil {
			return core.Result{}, fmt.Errorf("%s commit: %w", Name, err)
		}
		if commitRes.ExitCode != 0 {
			// Nothing staged after ignores — may still need to push ahead commits.
			if !snap.ahead && !strings.Contains(commitRes.Stdout, "nothing to commit") &&
				!strings.Contains(commitRes.Stderr, "nothing to commit") {
				return core.Feedback("%s: exit %d\nstdout:\n%s\nstderr:\n%s",
					Name, commitRes.ExitCode,
					strings.TrimSpace(commitRes.Stdout),
					strings.TrimSpace(commitRes.Stderr))
			}
			if !snap.ahead {
				return core.Result{Content: fmt.Sprintf(
					"nothing to persist after gates\nbranch %s head %s\nignored: %v\n",
					branch, snap.headSHA, ignored,
				)}, nil
			}
		} else {
			committed = true
		}
	}

	if !committed && !snap.ahead {
		return core.Result{Content: fmt.Sprintf(
			"nothing to persist after gates\nbranch %s head %s\nignored: %v\n",
			branch, snap.headSHA, ignored,
		)}, nil
	}

	force := strings.HasPrefix(branch, "naoki/")
	if refreshRemoteURL != nil {
		url, rerr := refreshRemoteURL(ctx)
		if rerr != nil {
			return core.Feedback("%s: refresh remote URL failed: %v", Name, rerr)
		}
		if err := gitpersist.SetOriginURL(ctx, env, ws, url); err != nil {
			return core.Feedback("%s: set origin URL failed: %v", Name, err)
		}
	}
	if err := gitPush(ctx, env, ws, branch, force); err != nil {
		return core.Feedback("%s: push failed: %v", Name, err)
	}

	headRes, err := env.Exec(ctx,
		[]string{"git", "-C", ws, "rev-parse", "HEAD"}, ws)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s rev-parse: %w", Name, err)
	}
	remainRes, err := env.Exec(ctx,
		[]string{"git", "-C", ws, "status", "--porcelain"}, ws)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s status: %w", Name, err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "persisted branch %s head %s\n", branch, strings.TrimSpace(headRes.Stdout))
	if committed {
		b.WriteString("committed and pushed\n")
	} else {
		b.WriteString("pushed existing commits\n")
	}
	if len(ignored) > 0 {
		fmt.Fprintf(&b, "appended to .gitignore: %s\n", strings.Join(ignored, ", "))
	}
	if remaining := strings.TrimSpace(remainRes.Stdout); remaining != "" {
		b.WriteString("uncommitted changes remain:\n")
		b.WriteString(remaining)
		b.WriteString("\n")
	} else {
		b.WriteString("working tree clean\n")
	}
	return core.Result{Content: b.String()}, nil
}

type snapshot struct {
	repo    bool
	branch  string
	dirty   bool
	ahead   bool
	headSHA string
}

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

func inspect(ctx context.Context, env output.Environment, ws string) (snapshot, error) {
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

func gitPush(ctx context.Context, env output.Environment, ws, branch string, force bool) error {
	args := []string{"git", "-C", ws, "push", "--set-upstream", "origin", "HEAD:" + branch}
	if force {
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

func appendGitignore(ctx context.Context, env output.Environment, ws string, patterns []string) ([]string, error) {
	gitignore := path.Join(ws, ".gitignore")
	existing := ""
	if data, err := core.EnvReadFile(ctx, env, gitignore); err == nil {
		existing = string(data)
	}
	var toAdd []string
	for _, p := range patterns {
		if gitpersist.IsProtectedIgnorePattern(p) {
			continue
		}
		if gitignoreHasPattern(existing, p) {
			continue
		}
		toAdd = append(toAdd, p)
	}
	if len(toAdd) == 0 {
		return nil, nil
	}
	var b strings.Builder
	b.WriteString(existing)
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		b.WriteByte('\n')
	}
	if !strings.Contains(existing, "# naoki persist") {
		b.WriteString("\n# naoki persist\n")
	}
	for _, p := range toAdd {
		b.WriteString(p)
		b.WriteByte('\n')
	}
	if err := core.EnvWriteFile(ctx, env, gitignore, b.String()); err != nil {
		return nil, err
	}
	return toAdd, nil
}

func refuseProtectedGitignoreDelta(ctx context.Context, env output.Environment, ws string) (string, error) {
	giPath := path.Join(ws, ".gitignore")
	work, err := core.EnvReadFile(ctx, env, giPath)
	if err != nil {
		return "", nil
	}
	headRes, err := env.Exec(ctx, []string{"git", "-C", ws, "show", "HEAD:.gitignore"}, ws)
	head := ""
	if err == nil && headRes.ExitCode == 0 {
		head = headRes.Stdout
	}
	added := gitpersist.ProtectedIgnoreLinesAdded(head, string(work))
	if len(added) == 0 {
		return "", nil
	}
	return gitpersist.FormatProtectedRefuse(added), nil
}

func gitignoreHasPattern(content, pattern string) bool {
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == strings.TrimSpace(pattern) {
			return true
		}
	}
	return false
}
