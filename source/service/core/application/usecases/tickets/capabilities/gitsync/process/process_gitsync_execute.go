package process

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	environmentlifecycle "naokiagents/service/core/application/services/environments/environmentlifecycle"
	"naokiagents/service/core/application/unit"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/services/ecosystem"
)

// Execute runs BOOT → MERGE → CLOSE. Conflict: Phase C resolve when wired,
// else abort + merge_conflict. Always closes.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (resp Response, err error) {
	if strings.TrimSpace(cmd.TicketID) == "" {
		return Response{}, fmt.Errorf("gitsync: ticket_id is required")
	}

	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("gitsync: get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("gitsync: ticket %s not found", cmd.TicketID)
	}

	baseBranch := strings.TrimSpace(cmd.BaseBranch)
	headBranch := strings.TrimSpace(cmd.HeadBranch)
	if headBranch == "" {
		headBranch = execlib.BranchName(cmd.TicketID)
	}

	orgID := strings.TrimSpace(cmd.OrganizationID)
	projectID := strings.TrimSpace(cmd.ProjectID)
	if orgID == "" {
		orgID = t.OrganizationID
	}
	if projectID == "" {
		tracker, terr := u.trackers.GetByID(ctx, t.TicketTrackerID)
		if terr != nil {
			return Response{}, fmt.Errorf("gitsync: get tracker: %w", terr)
		}
		if tracker == nil {
			return Response{}, fmt.Errorf("gitsync: tracker %s not found", t.TicketTrackerID)
		}
		projectID = tracker.ProjectID
		if orgID == "" {
			orgID = tracker.OrganizationID
		}
	}

	links, err := u.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil {
		return Response{}, fmt.Errorf("gitsync: list links: %w", err)
	}
	if len(links) == 0 {
		return Response{}, fmt.Errorf("gitsync: no repository links for project %s", projectID)
	}
	primary := links[0]
	if baseBranch == "" {
		baseBranch = strings.TrimSpace(primary.Link.DefaultBranch)
		if baseBranch == "" {
			baseBranch = "main"
		}
	}

	// Boot/materialize the exec branch so Update merges origin/<base> into HEAD (not base itself).
	envRow, _, err := u.ensureEnvironment(ctx, orgID, projectID, cmd.TicketID, cmd.EnvironmentID, primary.Repository.ID, headBranch)
	if err != nil {
		return Response{}, err
	}
	resp.EnvironmentID = envRow.ID

	// Always close after sync attempt (success or conflict) — D2/D6.
	defer func() {
		if envRow == nil {
			return
		}
		_, terr := u.lifecycle.Teardown(context.WithoutCancel(ctx), envRow.ID)
		if terr == nil {
			resp.Closed = true
		} else if err == nil {
			err = fmt.Errorf("gitsync: teardown: %w", terr)
		}
	}()

	group := sessionworkspace.NewGroup(cmd.TicketID, u.envs)
	host := agentlooptools.NewHost(u.ecosystems, group)
	pods := resolveAll(host)
	if len(pods) == 0 {
		return resp, fmt.Errorf("gitsync: environment %s has no workspace pods", envRow.ID)
	}
	var workspace unit.Executor
	for _, p := range pods {
		workspace = p
		break
	}

	refresh := func(ctx context.Context) (string, error) {
		// Registry keys on provider-native installation RID (GitHub numeric),
		// not our vcs_installations UUID (W3809 Phase C push failure on stage).
		instKey := strings.TrimSpace(primary.Repository.InstallationRID)
		if instKey == "" || u.vcs == nil {
			return "", nil
		}
		provider, perr := u.vcs.ForInstallation(ctx, instKey)
		if perr != nil {
			return "", perr
		}
		owner, name, serr := execbranch.SplitFullName(primary.Repository.FullName)
		if serr != nil {
			return "", serr
		}
		return provider.InstallationCloneURL(ctx, owner, name)
	}

	leaveMarkers := u.loop != nil && u.llm != nil
	update, uerr := gitensure.Update(ctx, workspace, gitensure.UpdateOptions{
		WorkspaceDir:         agentlooptools.WorkspacePath,
		BaseBranch:           baseBranch,
		PushBranch:           headBranch,
		AllowInPlace:         true,
		RefreshRemoteURL:     refresh,
		LeaveConflictMarkers: leaveMarkers,
	})
	resp.Code = update.Code
	resp.ConflictPaths = update.ConflictPaths
	resp.HeadSHA = update.HeadSHA
	resp.Message = update.Message
	if uerr != nil {
		if ge := gitensure.AsError(uerr); ge != nil && ge.Code == gitensure.CodeMergeConflict {
			paths := resp.ConflictPaths
			if len(paths) == 0 {
				paths = ge.Paths
			}
			if leaveMarkers {
				resolved, rerr := u.tryResolveConflict(
					ctx, group, workspace, agentlooptools.WorkspacePath, paths, headBranch, refresh,
					orgID, projectID, cmd.TicketID, cmd.JobID,
				)
				resp.Code = resolved.Code
				resp.ConflictPaths = resolved.ConflictPaths
				if len(resp.ConflictPaths) == 0 {
					resp.ConflictPaths = paths
				}
				resp.HeadSHA = resolved.HeadSHA
				resp.Message = resolved.Message
				if rerr != nil {
					return resp, rerr
				}
				return resp, nil
			}
			// Fase B: conflict is a handled outcome; job succeeds with merge_conflict.
			resp.Code = gitensure.CodeMergeConflict
			resp.ConflictPaths = paths
			resp.Message = ge.Message
			return resp, nil
		}
		return resp, uerr
	}
	return resp, nil
}

func (u *UseCase) ensureEnvironment(
	ctx context.Context,
	orgID, projectID, ticketID, environmentID, repositoryID, headBranch string,
) (*domainenvironment.Environment, bool, error) {
	if environmentID != "" {
		row, err := u.envs.GetByID(ctx, environmentID)
		if err != nil {
			return nil, false, err
		}
		// Same ticket + exec branch only; never treat a foreign/wrong-branch env as reusable.
		if canReuseEnv(row, ticketID, headBranch) {
			return row, false, nil
		}
	}

	active, err := u.envs.GetActiveByTicketID(ctx, ticketID)
	if err != nil {
		return nil, false, fmt.Errorf("gitsync: active env: %w", err)
	}
	if canReuseEnv(active, ticketID, headBranch) {
		eps, err := u.envs.ListEndpointsByEnvironmentID(ctx, active.ID)
		if err != nil {
			return nil, false, err
		}
		if len(eps) > 0 {
			return active, false, nil
		}
	}

	row, err := u.lifecycle.ProvisionBooting(ctx, interfaces.EnvironmentProvisionRequest{
		OrganizationID: orgID,
		ProjectID:      projectID,
		TicketID:       ticketID,
		RepositoryID:   repositoryID,
		Branch:         headBranch,
		CreatedBy:      "",
		TTL:            environmentlifecycle.AgenticIdleTTL,
	})
	if err != nil {
		return nil, false, fmt.Errorf("gitsync: provision: %w", err)
	}
	if _, err := u.envBoot.Execute(ctx, bootenvironment.Command{EnvironmentID: row.ID}); err != nil {
		_, _ = u.lifecycle.RequestTeardown(context.WithoutCancel(ctx), interfaces.EnvironmentTeardownRequest{
			EnvironmentID: row.ID,
		})
		return nil, true, fmt.Errorf("gitsync: boot: %w", err)
	}
	fresh, err := u.envs.GetByID(ctx, row.ID)
	if err != nil || fresh == nil {
		return row, true, fmt.Errorf("gitsync: reload after boot: %w", err)
	}
	if fresh.Status != domainenvironment.StatusRunning {
		return fresh, true, fmt.Errorf("gitsync: environment %s is %s after boot", fresh.ID, fresh.Status)
	}
	if err := u.extendAgenticIdle(ctx, fresh); err != nil {
		return fresh, true, err
	}
	return fresh, true, nil
}

func (u *UseCase) extendAgenticIdle(ctx context.Context, row *domainenvironment.Environment) error {
	expires := time.Now().Add(environmentlifecycle.AgenticIdleTTL)
	// Best effort, as in ticket execution: renewal never fails the sync.
	if err := u.ecosystems.Renew(ctx, ecosystem.EcosystemRef(row.ID), environmentlifecycle.AgenticIdleTTL); err != nil {
		slog.WarnContext(ctx, "environment idle ttl not renewed on the node", "environment", row.ID, "err", err)
	}
	row.ExpiresAt = &expires
	_ = u.envs.Update(ctx, *row)
	return nil
}

// canReuseEnv allows reuse only for this ticket's RUNNING env on the exec branch.
// Empty TicketID/Branch on legacy rows still reuse (cannot verify); mismatches never do.
func canReuseEnv(row *domainenvironment.Environment, ticketID, headBranch string) bool {
	if row == nil || row.Status != domainenvironment.StatusRunning {
		return false
	}
	if tid := strings.TrimSpace(row.TicketID); tid != "" && tid != ticketID {
		return false
	}
	if br := strings.TrimSpace(row.Branch); br != "" && br != headBranch {
		return false
	}
	return true
}
