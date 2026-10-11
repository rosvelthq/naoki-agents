package gitensure

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/services/agentruntime/tools/unit"
)

const defaultWorkspace = "/workspace"

// UpdateOptions controls merge + push of origin/<base> into the current branch.
type UpdateOptions struct {
	WorkspaceDir string
	BaseBranch   string
	// PushBranch is the remote ref to update (exec branch). Empty → current HEAD branch.
	PushBranch string
	// RefreshRemoteURL mints a fresh clone URL before push (optional).
	RefreshRemoteURL func(ctx context.Context) (cloneURL string, err error)
	// AllowInPlace when false skips update and returns branch_behind + CTA.
	// When true (RUNNING env + policy), attempts merge.
	AllowInPlace bool
	// LeaveConflictMarkers keeps the in-progress merge (conflict markers on
	// disk) instead of merge --abort. Used by W3809 Phase C resolve.
	LeaveConflictMarkers bool
}

// UpdateResult summarizes Update.
type UpdateResult struct {
	Code          Code
	ConflictPaths []string
	HeadSHA       string
	Pushed        bool
	Message       string
}

// Update fetches origin/<base>, merges into HEAD (merge, not rebase), and pushes
// the exec branch without --force. On conflict: merge --abort and report.
func Update(ctx context.Context, env unit.Executor, opt UpdateOptions) (UpdateResult, error) {
	if env == nil {
		return UpdateResult{}, fmt.Errorf("gitensure: environment is nil")
	}
	base := strings.TrimSpace(opt.BaseBranch)
	if base == "" {
		return UpdateResult{}, fmt.Errorf("gitensure: base branch is required")
	}
	ws := strings.TrimSpace(opt.WorkspaceDir)
	if ws == "" {
		ws = defaultWorkspace
	}

	detect, err := DetectWorkspace(ctx, env, ws, base)
	if err != nil {
		return UpdateResult{}, err
	}
	if detect.UpToDate {
		return UpdateResult{Code: CodeOK, HeadSHA: detect.HeadSHA, Message: "already up to date"}, nil
	}
	if !opt.AllowInPlace {
		return UpdateResult{
			Code:    CodeBranchBehind,
			Message: CTAEnqueueJob,
		}, behindError(detect.Behind, base, detect.Head)
	}

	if err := ensureFetchBase(ctx, env, ws, base); err != nil {
		return UpdateResult{}, err
	}

	mergeRef := "origin/" + base
	res, err := env.Exec(ctx, []string{"git", "-C", ws, "merge", "--no-edit", mergeRef}, ws)
	if err != nil {
		return UpdateResult{}, err
	}
	if res.ExitCode != 0 {
		paths := conflictPaths(ctx, env, ws)
		if !opt.LeaveConflictMarkers {
			_, _ = env.Exec(ctx, []string{"git", "-C", ws, "merge", "--abort"}, ws)
		}
		return UpdateResult{
			Code:          CodeMergeConflict,
			ConflictPaths: paths,
			Message:       strings.TrimSpace(res.Stderr + "\n" + res.Stdout),
		}, &Error{
			Code:    CodeMergeConflict,
			Message: "merge conflict while integrating " + mergeRef,
			Paths:   paths,
		}
	}

	head, err := revParse(ctx, env, ws, "HEAD")
	if err != nil {
		return UpdateResult{}, err
	}

	pushBranch := strings.TrimSpace(opt.PushBranch)
	if pushBranch == "" {
		br, berr := revParseAbbrev(ctx, env, ws)
		if berr != nil {
			return UpdateResult{}, berr
		}
		pushBranch = br
	}
	if isProtectedBranch(pushBranch) {
		return UpdateResult{}, fmt.Errorf("gitensure: refusing to push protected branch %q", pushBranch)
	}

	if opt.RefreshRemoteURL != nil {
		url, uerr := opt.RefreshRemoteURL(ctx)
		if uerr != nil {
			return UpdateResult{}, &Error{Code: CodePushFailed, Message: "refresh remote: " + uerr.Error()}
		}
		if strings.TrimSpace(url) != "" {
			if err := setRemoteURL(ctx, env, ws, url); err != nil {
				return UpdateResult{}, err
			}
		}
	}

	// Never --force on this path (W3809 D7).
	pushRes, err := env.Exec(ctx, []string{"git", "-C", ws, "push", "--set-upstream", "origin", "HEAD:" + pushBranch}, ws)
	if err != nil {
		return UpdateResult{}, err
	}
	if pushRes.ExitCode != 0 {
		errText := strings.TrimSpace(pushRes.Stderr)
		if errText == "" {
			errText = strings.TrimSpace(pushRes.Stdout)
		}
		return UpdateResult{Code: CodePushFailed, HeadSHA: head}, &Error{
			Code:    CodePushFailed,
			Message: fmt.Sprintf("git push: exit %d: %s", pushRes.ExitCode, errText),
		}
	}

	return UpdateResult{
		Code:    CodeBranchUpdated,
		HeadSHA: head,
		Pushed:  true,
		Message: "merged " + mergeRef + " and pushed " + pushBranch,
	}, nil
}
