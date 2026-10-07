package process

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	gsynclib "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process/library"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

const resolveSystemPrompt = `You are resolving a git merge conflict inside a Naoki GIT_SYNC_BASE job: the ticket branch is being updated with its base branch.

Rules:
- Resolve ONLY the listed conflicted paths. Do not rewrite unrelated files.
- Do NOT use accept-theirs / accept-ours globally (no checkout --theirs/--ours for the whole tree).
- Do NOT touch lockfiles or binaries if they appear — report_problem and stop.
- Edit files to remove conflict markers, keep a coherent result, then git_commit with the conflicted paths to complete the merge.
- Call done only when the merge is finished (no MERGE_HEAD / no unmerged paths).
- If you cannot resolve safely, give_up or report_problem.`

// tryResolveConflict runs the Phase C agent when loop+llm are wired.
// On success returns CodeBranchUpdated after push. On escalate/fail returns
// merge_conflict after abort. Always leaves the tree consistent (no half-merge).
func (u *UseCase) tryResolveConflict(
	ctx context.Context,
	group *sessionworkspace.Group,
	workspace unit.Executor,
	wsDir string,
	paths []string,
	pushBranch string,
	refresh func(context.Context) (string, error),
	orgID, projectID, ticketID, jobID string,
) (gitensure.UpdateResult, error) {
	if u.loop == nil || u.llm == nil {
		gitensure.AbortMerge(ctx, workspace, wsDir)
		return gitensure.UpdateResult{
			Code:          gitensure.CodeMergeConflict,
			ConflictPaths: paths,
			Message:       "merge conflict (resolve agent not configured)",
		}, nil
	}

	if bad := gitensure.EscalatePaths(paths); len(bad) > 0 {
		gitensure.AbortMerge(ctx, workspace, wsDir)
		return gitensure.UpdateResult{
			Code:          gitensure.CodeMergeConflict,
			ConflictPaths: paths,
			Message:       "escalate: deny-listed conflict paths: " + strings.Join(bad, ", "),
		}, nil
	}

	doneGate := func(ctx context.Context) (bool, string) {
		if gitensure.MergeInProgress(ctx, workspace, wsDir) {
			return false, "merge still in progress (MERGE_HEAD present); finish resolving and git_commit"
		}
		if rem := gitensure.RemainingConflicts(ctx, workspace, wsDir); len(rem) > 0 {
			return false, "still unmerged: " + strings.Join(rem, ", ")
		}
		return true, ""
	}

	host := agentlooptools.NewHost(u.ecosystems, group)
	tools := gsynclib.ResolveLoopTools(host, doneGate)
	userPrompt := fmt.Sprintf(
		"Conflicted paths while merging base into the exec branch:\n- %s\n\nResolve them, commit the merge, then call done.",
		strings.Join(paths, "\n- "),
	)

	maxIter := u.resolveMaxIterations
	if maxIter <= 0 {
		maxIter = 24
	}
	maxTok := u.resolveMaxTokens
	if maxTok <= 0 {
		maxTok = 8192
	}
	wall := u.resolveMaxWallClock
	if wall <= 0 {
		wall = 8 * time.Minute
	}

	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{
			{Role: output.LLMRoleSystem, Content: resolveSystemPrompt},
			{Role: output.LLMRoleUser, Content: userPrompt},
		},
		Tools:     tools,
		LLMClient: u.llm,
		Options: agentloopsvc.RunOptions{
			Model:         u.resolveModel,
			MaxIterations: maxIter,
			MaxTokens:     maxTok,
			MaxWallClock:  wall,
		},
		Usage: llmusage.Attribution{
			OrganizationID: orgID,
			ProjectID:      projectID,
			TurnKind:       llmusage.TurnKindAgentic,
			PlateKind:      llmusage.PlateTicket,
			PlateID:        ticketID,
			JobID:          jobID,
		},
	})
	if err != nil {
		gitensure.AbortMerge(ctx, workspace, wsDir)
		return gitensure.UpdateResult{
			Code:          gitensure.CodeMergeConflict,
			ConflictPaths: paths,
			Message:       "resolve agent error: " + err.Error(),
		}, nil
	}

	if gitensure.MergeInProgress(ctx, workspace, wsDir) || len(gitensure.RemainingConflicts(ctx, workspace, wsDir)) > 0 {
		rem := gitensure.RemainingConflicts(ctx, workspace, wsDir)
		gitensure.AbortMerge(ctx, workspace, wsDir)
		msg := "resolve agent left conflicts"
		if loopRes.StopReason != "" {
			msg += " (stop=" + string(loopRes.StopReason) + ")"
		}
		if len(rem) > 0 {
			msg += ": " + strings.Join(rem, ", ")
		}
		return gitensure.UpdateResult{
			Code:          gitensure.CodeMergeConflict,
			ConflictPaths: paths,
			Message:       msg,
		}, nil
	}

	head, perr := gitensure.PushBranch(ctx, workspace, wsDir, pushBranch, refresh)
	if perr != nil {
		return gitensure.UpdateResult{
			Code:    gitensure.CodePushFailed,
			HeadSHA: head,
			Message: "resolved locally but push failed: " + perr.Error(),
		}, perr
	}
	return gitensure.UpdateResult{
		Code:    gitensure.CodeBranchUpdated,
		HeadSHA: head,
		Pushed:  true,
		Message: "phase_c resolved conflicts and pushed " + pushBranch,
	}, nil
}
