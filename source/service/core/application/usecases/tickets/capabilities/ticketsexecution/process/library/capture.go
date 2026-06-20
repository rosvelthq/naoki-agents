package library

import (
	"context"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func WorkspaceDirtySample(ctx context.Context, env output.Environment) (bool, string) {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "status", "--porcelain"}, agentlooptools.WorkspacePath)
	if err != nil || res.ExitCode != 0 {
		return false, ""
	}
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		return false, ""
	}
	const cap = 2048
	if len(out) > cap {
		out = out[:cap] + "\n... (truncated)"
	}
	return true, out
}

func PushBranch(ctx context.Context, env output.Environment, branch string) error {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "push", "--set-upstream", "origin", branch},
		agentlooptools.WorkspacePath)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("git push exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

func CaptureDiff(ctx context.Context, env output.Environment, baseSHA string) (diff, headSHA string) {
	_, _ = env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "add", "-A"}, agentlooptools.WorkspacePath)
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "diff", "--staged", baseSHA}, agentlooptools.WorkspacePath)
	if err == nil && res.ExitCode == 0 {
		diff = res.Stdout
	}
	headRes, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "rev-parse", "HEAD"}, agentlooptools.WorkspacePath)
	if err == nil && headRes.ExitCode == 0 {
		headSHA = strings.TrimSpace(headRes.Stdout)
	}
	return diff, headSHA
}

// StatusForReason maps loop stop reasons to terminal attempt status (apply relies on this).
// BUDGET_TOKENS is retained for API stability; hatsu uses a soft token nudge and no longer hard-stops on tokens.
func StatusForReason(r ticketexecution.StoppedReason) ticketexecution.Status {
	switch r {
	case ticketexecution.StoppedReasonDone:
		return ticketexecution.StatusSucceeded
	case ticketexecution.StoppedReasonGaveUp,
		ticketexecution.StoppedReasonNeedsClarification,
		ticketexecution.StoppedReasonBlockedExternal,
		ticketexecution.StoppedReasonCriticalProblem,
		ticketexecution.StoppedReasonBudgetTokens,
		ticketexecution.StoppedReasonBudgetIterations,
		ticketexecution.StoppedReasonBudgetWallClock,
		ticketexecution.StoppedReasonStalled:
		return ticketexecution.StatusGaveUp
	case ticketexecution.StoppedReasonCancelled:
		return ticketexecution.StatusAborted
	default:
		return ticketexecution.StatusFailed
	}
}

func SanitizeRepoKey(k string) string { return strings.ReplaceAll(k, "/", "__") }

func HeadSHA(ctx context.Context, env output.Environment) (string, error) {
	res, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "rev-parse", "HEAD"}, agentlooptools.WorkspacePath)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("rev-parse exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return strings.TrimSpace(res.Stdout), nil
}

func CheckoutBranch(ctx context.Context, env output.Environment, repoKey, branchName string) error {
	coRes, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "checkout", "-b", branchName},
		agentlooptools.WorkspacePath)
	if err != nil {
		return fmt.Errorf("%s: checkout %s: %w", repoKey, branchName, err)
	}
	if coRes.ExitCode == 0 {
		return nil
	}

	fetchRes, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "fetch", "--depth=1", "origin", branchName},
		agentlooptools.WorkspacePath)
	if err != nil {
		return fmt.Errorf("%s: fetch %s: %w", repoKey, branchName, err)
	}
	if fetchRes.ExitCode != 0 {
		return fmt.Errorf("%s: checkout %s exit %d: %s",
			repoKey, branchName, coRes.ExitCode, strings.TrimSpace(coRes.Stderr))
	}

	co2, err := env.Exec(ctx,
		[]string{"git", "-C", agentlooptools.WorkspacePath, "checkout", "-b", branchName, "FETCH_HEAD"},
		agentlooptools.WorkspacePath)
	if err != nil {
		return fmt.Errorf("%s: checkout from FETCH_HEAD: %w", repoKey, err)
	}
	if co2.ExitCode != 0 {
		return fmt.Errorf("%s: checkout from FETCH_HEAD exit %d: %s",
			repoKey, co2.ExitCode, strings.TrimSpace(co2.Stderr))
	}
	return nil
}
