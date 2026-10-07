package gitpersist

import (
	"context"
	"errors"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
)

// DefaultPreRestoreMessage commits work the tree still had uncommitted before a
// restore overwrites it, so the restore loses nothing.
const DefaultPreRestoreMessage = "chore: persist session work before restore"

// RestoreOptions controls Restore.
type RestoreOptions struct {
	// Message is the restore commit's message.
	Message string
	// RefreshRemoteURL, when set, mints a fresh clone URL before each network
	// step (fetch, push), as Options.RefreshRemoteURL does for Persist.
	RefreshRemoteURL func(ctx context.Context) (cloneURL string, err error)
}

// RestoreStep names the step a restore stopped at. Callers report the step,
// not git's output, which can carry the remote URL and its token.
type RestoreStep string

const (
	RestoreInspect  RestoreStep = "inspect the workspace"
	RestoreSaveWork RestoreStep = "save uncommitted work"
	RestoreFetch    RestoreStep = "fetch the commit"
	RestoreApply    RestoreStep = "restore the files"
	RestoreCommit   RestoreStep = "commit the restore"
	RestorePush     RestoreStep = "push the branch"
)

// RestoreError is a restore that stopped at Step.
type RestoreError struct {
	Step RestoreStep
	Err  error
}

func (e *RestoreError) Error() string { return "restore: " + string(e.Step) + ": " + e.Err.Error() }
func (e *RestoreError) Unwrap() error { return e.Err }

// RestoreResult is what Restore did.
type RestoreResult struct {
	Branch string
	// HeadSHA is HEAD afterwards: the restore commit, or the unchanged head
	// when the files already matched sha.
	HeadSHA   string
	Committed bool
	Pushed    bool
}

// Restore makes /workspace's branch hold exactly the files of commit sha with
// a new commit on top of HEAD — history is never rewritten and the push is a
// normal one, so everything after sha stays reachable. Uncommitted work is
// persisted first (and a tree Persist refuses, e.g. secret-like paths, stops
// the restore). sha is fetched when the clone does not have it (shallow
// clones). A failed push after the commit still returns Committed: the
// workspace is restored and the next persist pushes the commit.
func Restore(ctx context.Context, env unit.Executor, sha string, opt RestoreOptions) (RestoreResult, error) {
	if env == nil {
		return RestoreResult{}, &RestoreError{Step: RestoreInspect, Err: errors.New("environment is nil")}
	}
	if !IsCommitSHA(sha) {
		return RestoreResult{}, &RestoreError{Step: RestoreInspect, Err: fmt.Errorf("%q is not a commit sha", sha)}
	}
	msg := strings.TrimSpace(opt.Message)
	if msg == "" {
		msg = "Restore to " + sha
	}
	ws := agentlooptools.WorkspacePath

	snap, err := inspect(ctx, env, ws)
	if err != nil {
		return RestoreResult{}, &RestoreError{Step: RestoreInspect, Err: err}
	}
	if !snap.repo {
		return RestoreResult{}, &RestoreError{Step: RestoreInspect, Err: errors.New("not a git repository")}
	}
	if snap.branch == "" || snap.branch == "HEAD" {
		return RestoreResult{}, &RestoreError{Step: RestoreInspect, Err: errors.New("HEAD is detached")}
	}
	if isProtectedBranch(snap.branch) {
		return RestoreResult{}, &RestoreError{Step: RestoreInspect, Err: fmt.Errorf("refusing to restore on %s", snap.branch)}
	}
	out := RestoreResult{Branch: snap.branch, HeadSHA: snap.headSHA}

	if snap.dirty {
		saved, err := Persist(ctx, env, Options{Message: DefaultPreRestoreMessage, RefreshRemoteURL: opt.RefreshRemoteURL})
		if err != nil {
			return out, &RestoreError{Step: RestoreSaveWork, Err: err}
		}
		if !saved.Committed {
			return out, &RestoreError{Step: RestoreSaveWork, Err: fmt.Errorf("not saved: %s", saved.Skipped)}
		}
	}

	if err := ensureCommit(ctx, env, ws, sha, opt); err != nil {
		return out, &RestoreError{Step: RestoreFetch, Err: err}
	}
	// Without --source's overlay mode, restore also deletes tracked files sha
	// does not have; --staged makes the index (the next commit) match too.
	if err := runGit(ctx, env, ws, "restore", "--source="+sha, "--staged", "--worktree", ":/"); err != nil {
		return out, &RestoreError{Step: RestoreApply, Err: err}
	}
	changed, err := stagedChanges(ctx, env, ws)
	if err != nil {
		return out, &RestoreError{Step: RestoreApply, Err: err}
	}
	if !changed {
		return out, nil
	}
	if err := gitCommit(ctx, env, ws, msg); err != nil {
		return out, &RestoreError{Step: RestoreCommit, Err: err}
	}
	out.Committed = true
	if head, err := headSHA(ctx, env, ws); err == nil && IsCommitSHA(head) {
		out.HeadSHA = head
	}
	if err := refreshOrigin(ctx, env, ws, Options{RefreshRemoteURL: opt.RefreshRemoteURL}); err != nil {
		return out, &RestoreError{Step: RestorePush, Err: err}
	}
	if err := gitPush(ctx, env, ws, out.Branch, false); err != nil {
		return out, &RestoreError{Step: RestorePush, Err: err}
	}
	out.Pushed = true
	return out, nil
}

// ensureCommit fetches sha unless the clone already has it. Session clones are
// shallow, so the fetch asks for that one commit only.
func ensureCommit(ctx context.Context, env unit.Executor, ws, sha string, opt RestoreOptions) error {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "cat-file", "-e", sha + "^{commit}"}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode == 0 {
		return nil
	}
	if err := refreshOrigin(ctx, env, ws, Options{RefreshRemoteURL: opt.RefreshRemoteURL}); err != nil {
		return err
	}
	return runGit(ctx, env, ws, "fetch", "--no-tags", "--depth=1", "origin", sha)
}

// stagedChanges reports whether the index differs from HEAD.
func stagedChanges(ctx context.Context, env unit.Executor, ws string) (bool, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "diff", "--cached", "--quiet"}, ws)
	if err != nil {
		return false, err
	}
	switch res.ExitCode {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, fmt.Errorf("git diff --cached: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
}

// runGit runs one git subcommand in ws that must exit 0.
func runGit(ctx context.Context, env unit.Executor, ws string, args ...string) error {
	res, err := env.Exec(ctx, append([]string{"git", "-C", ws}, args...), ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		errText := strings.TrimSpace(res.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(res.Stdout)
		}
		return fmt.Errorf("git %s: exit %d: %s", args[0], res.ExitCode, errText)
	}
	return nil
}
