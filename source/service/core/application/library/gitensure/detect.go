package gitensure

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/services/agentruntime/tools/unit"
	"naokiagents/service/core/domain/vcs"
)

// TipReader reads remote branch tips (subset of VCSProvider).
type TipReader interface {
	GetLatestCommit(ctx context.Context, owner, repo, branch string) (*vcs.Commit, error)
}

// BranchComparer reports how far head is ahead/behind base (GitHub compare).
type BranchComparer interface {
	CompareBranches(ctx context.Context, owner, repo, base, head string) (ahead, behind int, err error)
}

// DetectResult summarizes detect outcome.
type DetectResult struct {
	Code     Code
	Behind   int
	Ahead    int
	BaseSHA  string
	HeadSHA  string
	Base     string
	Head     string
	CTA      string // set when CodeBranchBehind
	UpToDate bool
}

// DetectRemote compares head vs base via VCS API (no environment / no boot).
// Prefer BranchComparer when available; otherwise unequal tips → behind + CTA.
func DetectRemote(ctx context.Context, tips TipReader, owner, repo, baseBranch, headBranch string) (DetectResult, error) {
	owner = strings.TrimSpace(owner)
	repo = strings.TrimSpace(repo)
	base := strings.TrimSpace(baseBranch)
	head := strings.TrimSpace(headBranch)
	if tips == nil {
		return DetectResult{}, fmt.Errorf("gitensure: tip reader is nil")
	}
	if owner == "" || repo == "" || base == "" || head == "" {
		return DetectResult{}, fmt.Errorf("gitensure: owner, repo, base, and head are required")
	}

	out := DetectResult{Base: base, Head: head, Code: CodeOK}

	if cmp, ok := tips.(BranchComparer); ok {
		ahead, behind, err := cmp.CompareBranches(ctx, owner, repo, base, head)
		if err != nil {
			return DetectResult{}, &Error{Code: CodeFetchFailed, Message: err.Error()}
		}
		out.Ahead, out.Behind = ahead, behind
		if behind > 0 {
			out.Code = CodeBranchBehind
			out.CTA = CTAEnqueueJob
			out.UpToDate = false
			return out, nil
		}
		out.UpToDate = true
		return out, nil
	}

	baseCommit, err := tips.GetLatestCommit(ctx, owner, repo, base)
	if err != nil {
		return DetectResult{}, &Error{Code: CodeFetchFailed, Message: fmt.Sprintf("base tip: %v", err)}
	}
	headCommit, err := tips.GetLatestCommit(ctx, owner, repo, head)
	if err != nil {
		return DetectResult{}, &Error{Code: CodeFetchFailed, Message: fmt.Sprintf("head tip: %v", err)}
	}
	if baseCommit != nil {
		out.BaseSHA = baseCommit.SHA
	}
	if headCommit != nil {
		out.HeadSHA = headCommit.SHA
	}
	if out.BaseSHA != "" && out.BaseSHA == out.HeadSHA {
		out.UpToDate = true
		return out, nil
	}
	// Unequal tips without compare: treat as behind (fail + CTA; never boot here).
	out.Code = CodeBranchBehind
	out.Behind = 1
	out.CTA = CTAEnqueueJob
	out.UpToDate = false
	return out, nil
}

// DetectWorkspace reports whether the RUNNING workspace is behind origin/<base>.
// Deepens shallow clones as needed before counting.
func DetectWorkspace(ctx context.Context, env unit.Executor, workspaceDir, baseBranch string) (DetectResult, error) {
	if env == nil {
		return DetectResult{}, fmt.Errorf("gitensure: environment is nil")
	}
	base := strings.TrimSpace(baseBranch)
	if base == "" {
		return DetectResult{}, fmt.Errorf("gitensure: base branch is required")
	}
	ws := strings.TrimSpace(workspaceDir)
	if ws == "" {
		ws = defaultWorkspace
	}

	out := DetectResult{Base: base, Code: CodeOK}
	if err := ensureFetchBase(ctx, env, ws, base); err != nil {
		return DetectResult{}, err
	}

	behind, ahead, headSHA, err := countDivergence(ctx, env, ws, base)
	if err != nil {
		return DetectResult{}, err
	}
	out.Behind, out.Ahead, out.HeadSHA = behind, ahead, headSHA
	branchRes, _ := env.Exec(ctx, []string{"git", "-C", ws, "rev-parse", "--abbrev-ref", "HEAD"}, ws)
	out.Head = strings.TrimSpace(branchRes.Stdout)

	if behind > 0 {
		out.Code = CodeBranchBehind
		out.CTA = CTAEnqueueJob
		out.UpToDate = false
		return out, nil
	}
	out.UpToDate = true
	return out, nil
}
