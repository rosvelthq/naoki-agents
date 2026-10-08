package sessionagent

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
)

// syncBaseTimeout bounds all best-effort workspace syncs for one turn.
const syncBaseTimeout = 60 * time.Second

// syncBaseBeforeTurn silently integrates each running workspace's configured
// base branch. It is deliberately best effort: a failed or conflicted sync
// must never prevent the agent from answering the turn.
func (s *service) syncBaseBeforeTurn(ctx context.Context, req interfaces.SessionAgentTurnRequest) {
	if s.envs == nil || s.ecosystems == nil || s.links == nil || req.Ticket == nil {
		return
	}
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncBaseTimeout)
	defer cancel()

	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" && s.trackers != nil {
		tracker, err := s.trackers.GetByID(syncCtx, req.Ticket.TicketTrackerID)
		if err != nil || tracker == nil {
			slog.Warn("session base sync skipped: tracker unavailable", "ticket", req.Ticket.ID, "err", err)
			return
		}
		projectID = tracker.ProjectID
	}
	if projectID == "" {
		return
	}
	links, err := s.links.ListByProjectWithRepo(syncCtx, projectID)
	if err != nil {
		slog.Warn("session base sync skipped: repository links unavailable", "ticket", req.Ticket.ID, "err", err)
		return
	}
	baseByRepo := make(map[string]string, len(links))
	for _, row := range links {
		name := strings.TrimSpace(row.Repository.FullName)
		if name == "" {
			continue
		}
		base := strings.TrimSpace(row.Link.DefaultBranch)
		if base == "" {
			base = "main"
		}
		baseByRepo[name] = base
	}

	host := agentlooptools.NewHost(s.ecosystems, sessionworkspace.NewGroup(req.Ticket.ID, s.envs))
	for _, workspace := range host.WorkspaceNames() {
		if syncCtx.Err() != nil {
			slog.Warn("session base sync timed out", "workspace", workspace)
			return
		}
		env, ok := host.ResolveWorkspace(workspace)
		if !ok {
			continue
		}
		s.syncWorkspaceBase(syncCtx, req.Ticket.ID, workspace, env, baseByRepo)
	}
}

func (s *service) syncWorkspaceBase(ctx context.Context, ticketID, workspace string, env unit.Executor, baseByRepo map[string]string) {
	clean, err := workspaceClean(ctx, env)
	if err != nil {
		slog.Warn("session base sync skipped", "workspace", workspace, "code", "status_failed", "behind", 0, "err", err)
		return
	}
	if !clean {
		slog.Info("session base sync skipped", "workspace", workspace, "code", "workspace_dirty", "behind", 0)
		return
	}
	if gitensure.MergeInProgress(ctx, env, agentlooptools.WorkspacePath) {
		slog.Info("session base sync skipped", "workspace", workspace, "code", "merge_in_progress", "behind", 0)
		return
	}
	owner, repo, err := originOwnerRepo(ctx, env)
	if err != nil {
		slog.Warn("session base sync skipped", "workspace", workspace, "code", "origin_unavailable", "behind", 0, "err", err)
		return
	}
	base, ok := baseByRepo[owner+"/"+repo]
	if !ok {
		slog.Info("session base sync skipped", "workspace", workspace, "code", "repository_unlinked", "behind", 0)
		return
	}
	result, err := gitensure.Update(ctx, env, gitensure.UpdateOptions{
		WorkspaceDir:         agentlooptools.WorkspacePath,
		BaseBranch:           base,
		AllowInPlace:         true,
		RefreshRemoteURL:     s.refreshRemoteURLForEnv(ticketID, env),
		LeaveConflictMarkers: false,
	})
	if err != nil {
		code := "update_failed"
		if gitErr := gitensure.AsError(err); gitErr != nil {
			code = string(gitErr.Code)
		}
		slog.Warn("session base sync failed", "workspace", workspace, "code", code, "behind", result.Behind, "err", err)
		return
	}
	slog.Info("session base sync complete", "workspace", workspace, "code", result.Code, "behind", result.Behind)
}

func workspaceClean(ctx context.Context, env unit.Executor) (bool, error) {
	res, err := env.Exec(ctx, []string{"git", "-C", agentlooptools.WorkspacePath, "status", "--porcelain"}, agentlooptools.WorkspacePath)
	if err != nil {
		return false, err
	}
	if res.ExitCode != 0 {
		return false, gitCommandError("git status --porcelain", res)
	}
	return strings.TrimSpace(res.Stdout) == "", nil
}

func gitCommandError(command string, res unit.Result) error {
	message := strings.TrimSpace(res.Stderr)
	if message == "" {
		message = strings.TrimSpace(res.Stdout)
	}
	return &gitensure.Error{Code: gitensure.CodeNotARepo, Message: command + ": " + message}
}
