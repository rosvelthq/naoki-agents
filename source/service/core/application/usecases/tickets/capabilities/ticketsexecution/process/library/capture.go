package library

import (
	"context"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/ticketexecution"
)

func WorkspaceDirtySample(ctx context.Context, env unit.Executor) (bool, string) {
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

const maxDirtyPathsLogged = 20

// PorcelainDirtySummary counts non-empty porcelain lines and returns up to
// maxDirtyPathsLogged file paths with the XY status prefix stripped.
func PorcelainDirtySummary(porcelain string) (dirtyFiles int, paths []string) {
	for _, line := range strings.Split(porcelain, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			continue
		}
		dirtyFiles++
		if len(paths) >= maxDirtyPathsLogged {
			continue
		}
		path := line
		if len(line) >= 3 && line[2] == ' ' {
			path = line[3:]
		}
		if idx := strings.LastIndex(path, " -> "); idx >= 0 {
			path = path[idx+len(" -> "):]
		}
		paths = append(paths, path)
	}
	return dirtyFiles, paths
}

func PushBranch(ctx context.Context, env unit.Executor, branch string) error {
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

func CaptureDiff(ctx context.Context, env unit.Executor, baseSHA string) (diff, headSHA string) {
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

func HeadSHA(ctx context.Context, env unit.Executor) (string, error) {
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
