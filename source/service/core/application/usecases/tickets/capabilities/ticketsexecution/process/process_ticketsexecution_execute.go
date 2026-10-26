package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	ticketloop "naokiagents/service/core/application/library/agentloop/ticketloop"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/ensurepr"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/limits"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/application/library/preflightgate"
	"naokiagents/service/core/application/library/sessionworkspace"
	evalappend "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	"naokiagents/service/core/application/library/tracing"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/promptresolver"
	"naokiagents/service/core/application/unit"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	execpublish "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.JobID == "" {
		return Response{}, errors.New("processexecution: JobID is required")
	}
	if cmd.TicketID == "" {
		return Response{}, errors.New("processexecution: TicketID is required")
	}

	resolved, gate, err := u.preflight(ctx, cmd.JobID, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	if gate != nil {
		tracing.LoggerFromContext(ctx, u.log).Log(domainlog.NewWarn("execution preflight gate failed",
			domainlog.Fields("job_id", cmd.JobID, "ticket_id", cmd.TicketID, "reason", gate.Reason, "note", gate.Note)))
		return u.gateResponse(cmd, resolved, gate), nil
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionOpeningAttempt,
	})
	att, err := u.openAttempt(ctx, resolved, cmd.JobID)
	if err != nil {
		return Response{}, err
	}

	branch := execlib.BranchName(cmd.TicketID)
	sessions, units, releaseWorkspaces, err := u.bootstrapWorkspaces(ctx, cmd.JobID, cmd.TicketID, resolved, branch)
	if err != nil {
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonSetupFailed, err.Error(), nil), nil
	}
	// Each bootstrap path returns its own cleanup, because they mean different
	// things and the old pod.Ecosystem interface hid that: a preview's Disconnect
	// was a no-op — the environment outlives the job — while a legacy boot's tore
	// the workspaces down. Same call, opposite consequence.
	defer releaseWorkspaces()

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionEnteringAgentLoop,
	})
	if u.loop == nil {
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, "agent loop is not configured", out), nil
	}

	host := agentlooptools.NewHost(u.ecosystems, units)
	summary := u.evaluationSummary(ctx, cmd.TicketID, cmd.EvaluationRef)
	catalog := proclib.WorkspaceCatalog(sessions)
	if u.promptResolver == nil {
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, "prompt resolver is not configured", out), nil
	}
	tracker, err := u.trackers.GetByID(ctx, resolved.Ticket.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("tracker not found: %s", resolved.Ticket.TicketTrackerID)
	}
	links, err := u.links.ListByProject(ctx, tracker.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list repo links: %w", err)
	}
	linkIDs := make([]string, 0, len(links))
	for _, l := range links {
		linkIDs = append(linkIDs, l.ID)
	}
	agentID := ""
	if resolved.Ticket.AssignedAgentID != nil {
		agentID = *resolved.Ticket.AssignedAgentID
	}
	jobScope := proclib.JobScopeFromTracker(tracker, cmd.TicketID)
	naokiHost := naoki.NewHost(jobScope, proclib.NaokiRepos(u.tickets, u.trackers, u.events, u.projects, u.log))

	// The NAOKIFILE tools record what they proved here; the done gate reads it.
	// One ledger per run, so evidence cannot leak between executions.
	naokifileLedger := completiongate.NewLedger()
	tools := proclib.ExecutionLoopTools(host, naokiHost, u.webSearch, u.webFetch, proclib.MCPDeps{
		Provider:  u.mcpProvider,
		Servers:   u.mcpServers,
		OrgID:     tracker.OrganizationID,
		ProjectID: tracker.ProjectID,
	},
		proclib.NaokifileToolDeps(u.naokifilePars, u.naokifileBuild, naokifileLedger),
		proclib.NaokifileCompletionGate(sessions, naokifileLedger, u.log))

	// Tools are built before the prompt because system skills attach off what is
	// actually mounted: resolving the prompt first would describe a tool surface
	// the agent may not have.
	toolNames := make([]string, 0, len(tools))
	for _, t := range tools {
		toolNames = append(toolNames, t.Schema().Name)
	}

	system, err := u.promptResolver.ResolveSystem(ctx, promptresolver.Input{
		AgentID:           agentID,
		ProjectID:         tracker.ProjectID,
		RepoLinkIDs:       linkIDs,
		JobKind:           string(job.KindExecution),
		ToolNames:         toolNames,
		Ticket:            resolved.Ticket,
		EvaluationSummary: summary,
		Workspaces:        catalog,
	})
	if err != nil {
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, fmt.Sprintf("resolve system prompt: %v", err), out), nil
	}
	loopEvents := ticketloop.BroadcastRunEvents(u.broadcast, u.workerActivity, []string{cmd.TicketID}, cmd.JobID, string(job.KindExecution))
	marker := ticketloop.RunMarker(cmd.JobLogID, cmd.JobID)
	started := time.Now().UTC()
	threadID, parentID, err := ticketloop.EnsureJobParent(ctx, u.tickets, u.broadcast, cmd.TicketID, marker, "Execution at base")
	if err != nil {
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, fmt.Sprintf("system parent: %v", err), out), nil
	}
	if merged := ticketloop.MergeBroadcastAndReplies(loopEvents, ticketloop.SystemReplyEvents(u.tickets, u.broadcast, cmd.TicketID, threadID, parentID, tools)); merged != nil {
		loopEvents = *merged
	}
	readerAgent := agentID
	if readerAgent == "" {
		readerAgent = "execution"
	}
	ctx = agentlooptools.WithReader(ctx, "ticket-execution:"+threadID+":agent:"+readerAgent)
	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{
			{Role: output.LLMRoleSystem, Content: system + "\n\n" + proclib.NaokiToolsPromptSection},
			{Role: output.LLMRoleUser, Content: "Begin implementing this ticket now. Explore the workspaces, follow the plan, and deliver the change."},
		},
		Tools:     tools,
		LLMClient: u.llm,
		Events:    &loopEvents,
		Usage: llmusage.Attribution{
			OrganizationID: resolved.Ticket.OrganizationID,
			ProjectID:      tracker.ProjectID,
			TurnKind:       llmusage.TurnKindTicketExecution,
			PlateKind:      llmusage.PlateTicket,
			PlateID:        cmd.TicketID,
			JobID:          cmd.JobID,
		},
	})
	seal := func(body string) {
		_ = ticketloop.SealJobParent(ctx, u.tickets, u.broadcast, cmd.TicketID, threadID, parentID, marker, body)
	}
	if err != nil {
		seal(formatExecSeal(cmd.JobLogID, cmd.JobID, att, started, loopRes, err.Error()))
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, fmt.Sprintf("loop: %v", err), out), nil
	}

	att = proclib.ApplyLoopMetrics(att, loopRes)
	seal(formatExecSeal(cmd.JobLogID, cmd.JobID, att, started, loopRes, ""))
	return u.buildResponse(cmd.JobID, resolved.Ticket.Purpose, u.captureOutcomes(ctx,
		cmd.JobID, cmd.TicketID, resolved.Ticket.Purpose, att, sessions, loopRes.FinalMessage,
	)), nil
}

func formatExecSeal(
	jobLogID, jobID string,
	att ticketexecution.Attempt,
	started time.Time,
	loopRes agentloopsvc.RunResult,
	errNote string,
) string {
	body := execpublish.FormatTrackerComment(jobLogID, jobID, att, loopRes.FinalMessage, nil)
	var extra strings.Builder
	if !started.IsZero() {
		d := time.Since(started).Round(time.Second)
		if d < time.Second {
			d = time.Second
		}
		fmt.Fprintf(&extra, "**Duration:** %s\n", d)
	}
	if errNote != "" {
		fmt.Fprintf(&extra, "**Error:** %s\n", strings.TrimSpace(errNote))
	}
	if extra.Len() == 0 {
		return body
	}
	return strings.TrimRight(body, "\n") + "\n\n" + extra.String()
}

func (u *UseCase) preflight(ctx context.Context, jobID, ticketID string) (*proclib.Resolved, *interfaces.PreflightFailure, error) {
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{ticketID}, JobID: jobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionResolvingWorkspaces,
	})
	tk, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, nil, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, nil, fmt.Errorf("ticket not found: %s", ticketID)
	}
	if tk.IsInteractive() {
		return &proclib.Resolved{Ticket: tk}, preflightgate.InteractivePipeline(ticketID), nil
	}
	r := &proclib.Resolved{Ticket: tk}

	tracker, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return r, nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return r, nil, fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}
	r.ProjectID = tracker.ProjectID
	r.OrganizationID = tracker.OrganizationID

	repoLinks, err := u.links.ListByProjectWithRepo(ctx, r.ProjectID)
	if err != nil {
		return r, nil, fmt.Errorf("list repo links: %w", err)
	}
	if len(repoLinks) == 0 {
		return r, nil, errors.New("project has no linked repositories")
	}

	envOverrides := map[string]string{}
	valueTarget := variable.ValueTarget(tk.ActiveValueTarget)
	if valueTarget == "" {
		valueTarget = variable.ValueTargetDevelopment
	}

	r.Workspaces = make([]interfaces.ExecWorkspace, 0, len(repoLinks))
	for _, row := range repoLinks {
		ws, gate, err := u.resolveWorkspace(ctx, r.ProjectID, row.Link, row.Repository, tk.ID, valueTarget, envOverrides)
		if err != nil {
			return r, nil, err
		}
		if gate != nil {
			return r, gate, nil
		}
		r.Workspaces = append(r.Workspaces, ws)
	}
	if gate := u.checkDependencyPreflight(ctx, jobID, ticketID); gate != nil {
		return r, gate, nil
	}
	return r, nil, nil
}

func (u *UseCase) checkDependencyPreflight(ctx context.Context, jobID, ticketID string) *interfaces.PreflightFailure {
	if u.deps == nil {
		return nil
	}
	blocker, err := u.deps.PreflightCheck(ctx, ticketID, jobID)
	if err != nil {
		return preflightgate.SetupFailed("dependency", "preflight analyze", err)
	}
	if blocker == nil {
		return nil
	}
	return preflightgate.BlockedDependency(blocker.BlockerTicketID, blocker.Reason)
}

func (u *UseCase) resolveWorkspace(ctx context.Context, projectID string, link vcs.RepositoryLink, repo vcs.Repository, ticketID string, valueTarget variable.ValueTarget, envOverrides map[string]string) (interfaces.ExecWorkspace, *interfaces.PreflightFailure, error) {
	owner, name, err := execbranch.SplitFullName(repo.FullName)
	if err != nil {
		return interfaces.ExecWorkspace{}, nil, fmt.Errorf("link %s: %w", link.ID, err)
	}
	ws := interfaces.ExecWorkspace{
		Repo:      repo,
		Owner:     owner,
		Name:      name,
		ShortName: name,
		Branch:    preflightgate.LinkDefaultBranch(link.DefaultBranch),
	}

	inst, err := u.installations.GetByID(ctx, repo.InstallationID)
	if err != nil {
		return ws, nil, fmt.Errorf("get installation %s: %w", repo.InstallationID, err)
	}
	if inst == nil {
		return ws, nil, fmt.Errorf("installation %s not found", repo.InstallationID)
	}
	provider, err := u.vcs.ForInstallation(ctx, inst.InstallationRID)
	if err != nil {
		return ws, nil, fmt.Errorf("vcs provider: %w", err)
	}
	ws.Provider = provider
	ws.InstallationRID = inst.InstallationRID

	build, err := u.imageBuilds.GetLatest(ctx, repo.ID)
	if err != nil {
		return ws, nil, fmt.Errorf("repo image lookup %s: %w", repo.FullName, err)
	}
	if gate := preflightgate.MissingRepoImage(build, repo.FullName); gate != nil {
		return ws, gate, nil
	}
	ws.Build = build

	nfBytes, err := u.naokifileRes.Resolve(ctx, repo.ID)
	if err != nil {
		return ws, preflightgate.SetupFailed(repo.FullName, "resolve naokifile", err), nil
	}
	parsed, err := u.naokifilePars.Parse(ctx, nfBytes.Content)
	if err != nil {
		return ws, preflightgate.SetupFailed(repo.FullName, "parse naokifile", err), nil
	}
	ws.Naoki = parsed.Naokifile

	envRes, err := u.envResolver.ResolveRuntime(ctx, interfaces.ResolveRuntimeInput{
		ProjectID:            projectID,
		RepositoryID:         repo.ID,
		ValueTarget:          valueTarget,
		TicketID:             ticketID,
		ImageEnv:             ws.Naoki.MergedImageEnvironment(),
		WorkflowsEnv:         ws.Naoki.MergedWorkflowsEnvironment(),
		PerJobOverrides:      envOverrides,
		IntegrationTemplates: integrationrefs.RuntimeTemplates(ws.Naoki),
	})
	if err != nil {
		return ws, nil, fmt.Errorf("resolve runtime env for %s: %w", repo.FullName, err)
	}
	if gate := preflightgate.AwaitingConfiguration(envRes, repo.FullName); gate != nil {
		return ws, gate, nil
	}
	ws.Env = envRes
	return ws, nil, nil
}

func (u *UseCase) openAttempt(ctx context.Context, resolved *proclib.Resolved, jobID string) (ticketexecution.Attempt, error) {
	att := ticketexecution.Attempt{
		ID:        proclib.NewAttemptID(),
		TicketID:  resolved.Ticket.ID,
		JobID:     jobID,
		Status:    ticketexecution.StatusRunning,
		StartedAt: time.Now(),
	}
	if resolved.Ticket == nil || u.ticketMove == nil {
		return att, nil
	}

	running := ticket.AgenticRunning
	if _, err := u.ticketMove.Move(ctx, resolved.Ticket.ID, ticket.MoveCommand{
		Status:    ticket.StatusInProgress,
		Substatus: string(ticket.StatusInProgress),
		Agentic:   &running,
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)},
		Reason:    "execution job started",
	}); err != nil {
		return att, fmt.Errorf("ticket %s: move running: %w", resolved.Ticket.ID, err)
	}
	return att, nil
}

func (u *UseCase) evaluationSummary(ctx context.Context, ticketID string, evaluationRef *string) string {
	if evaluationRef == nil || strings.TrimSpace(*evaluationRef) == "" {
		return ""
	}
	ev, err := u.events.GetByID(ctx, *evaluationRef)
	if err != nil || ev == nil {
		return ""
	}
	if ev.Kind != ticketevent.KindEvaluated || ev.TicketID != ticketID {
		return ""
	}
	return evalappend.TechnicalMessage(ev.Payload)
}

func (u *UseCase) bootstrapWorkspaces(ctx context.Context, jobID, ticketID string, resolved *proclib.Resolved, branchName string) ([]*proclib.Session, agentlooptools.Units, func(), error) {
	if u.ecosystems == nil {
		return nil, nil, nil, fmt.Errorf("ecosystems service not configured")
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{ticketID}, JobID: jobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionBootingWorkspaces,
	})

	if u.environments != nil && u.lifecycle != nil && u.envBoot != nil {
		sessions, units, release, err := u.bootstrapPreviewWorkspaces(ctx, ticketID, resolved, branchName)
		if err != nil {
			return nil, nil, nil, err
		}
		return sessions, units, release, nil
	}

	return u.bootstrapLegacyWorkspaces(ctx, jobID, ticketID, resolved, branchName)
}

// bootstrapPreviewWorkspaces reuses a RUNNING preview env from evaluation (or boots
// one synchronously) so execution shares the same machine/ports/SETUP as preview.
func (u *UseCase) bootstrapPreviewWorkspaces(ctx context.Context, ticketID string, resolved *proclib.Resolved, branchName string) ([]*proclib.Session, agentlooptools.Units, func(), error) {
	ttl, err := u.previewTTL(ctx, resolved.OrganizationID)
	if err != nil {
		return nil, nil, nil, err
	}
	active, err := u.environments.GetActiveByTicketID(ctx, ticketID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("check active environment: %w", err)
	}
	needBoot := active == nil || active.Status != domainenvironment.StatusRunning
	if active != nil && active.Status == domainenvironment.StatusRunning {
		eps, err := u.environments.ListEndpointsByEnvironmentID(ctx, active.ID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("list endpoints: %w", err)
		}
		if len(eps) == 0 {
			needBoot = true
		}
	}

	if needBoot {
		if active != nil {
			return nil, nil, nil, fmt.Errorf("environment %s is %s; tear down before execution boot", active.ID, active.Status)
		}
		entry := envshared.EntryWorkspace(resolved.Workspaces)
		digest := ""
		if entry.Build != nil {
			digest = entry.Build.Digest
		}
		row, err := u.lifecycle.ProvisionBooting(ctx, interfaces.EnvironmentProvisionRequest{
			OrganizationID: resolved.OrganizationID,
			ProjectID:      resolved.ProjectID,
			TicketID:       ticketID,
			RepositoryID:   entry.Repo.ID,
			Branch:         entry.Branch,
			ImageDigest:    digest,
			CreatedBy:      "",
			TTL:            ttl,
		})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("provision environment: %w", err)
		}
		if _, err := u.envBoot.Execute(ctx, bootenvironment.Command{EnvironmentID: row.ID}); err != nil {
			_, _ = u.lifecycle.RequestTeardown(context.WithoutCancel(ctx), interfaces.EnvironmentTeardownRequest{
				EnvironmentID: row.ID,
			})
			return nil, nil, nil, fmt.Errorf("boot environment: %w", err)
		}
		active, err = u.environments.GetByID(ctx, row.ID)
		if err != nil || active == nil {
			return nil, nil, nil, fmt.Errorf("reload environment after boot: %w", err)
		}
	}

	if err := u.extendPreviewTTL(ctx, active, ttl); err != nil {
		return nil, nil, nil, err
	}

	group := sessionworkspace.NewGroup(ticketID, u.environments)
	host := agentlooptools.NewHost(u.ecosystems, group)
	attached := make(map[string]unit.Executor)
	for _, name := range host.WorkspaceNames() {
		if env, ok := host.ResolveWorkspace(name); ok {
			attached[name] = env
		}
	}
	if len(attached) == 0 {
		return nil, nil, nil, fmt.Errorf("environment %s has no attached workspaces", active.ID)
	}

	purpose := ticket.Purpose("")
	if resolved.Ticket != nil {
		purpose = resolved.Ticket.Purpose
	}
	sessions := make([]*proclib.Session, 0, len(resolved.Workspaces))
	for _, ws := range resolved.Workspaces {
		key := envshared.ServiceName(envshared.Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		face := key
		env, ok := attached[face]
		if !ok {
			face = ws.ShortName
			env, ok = attached[face]
		}
		if !ok && len(attached) == 1 {
			for k, e := range attached {
				env, face, ok = e, k, true
				break
			}
		}
		if !ok {
			return nil, nil, nil, fmt.Errorf("%s/%s: workspace %q not in environment", ws.Owner, ws.Name, key)
		}
		// Prompt catalog uses ShortName; endpoints are keyed by container/service
		// name (e.g. "web"). Alias so tools accept either.
		group.Alias(ws.ShortName, face)
		group.Alias(envshared.ServiceName(envshared.Service{ShortName: ws.ShortName, Naoki: ws.Naoki}), face)
		if purpose != ticket.PurposeInvestigation {
			if err := u.ensureExecutionPR(ctx, ws, branchName); err != nil {
				return nil, nil, nil, err
			}
		}
		baseSHA, err := proclib.HeadSHA(ctx, env)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("%s/%s: read base sha: %w", ws.Owner, ws.Name, err)
		}
		sessions = append(sessions, &proclib.Session{
			Env:        ws,
			Face:       face,
			Pod:        env,
			BranchName: branchName,
			BaseSHA:    baseSHA,
		})
	}
	// The preview environment outlives this job on purpose, so there is nothing to
	// release. This was Group.Disconnect() returning nil.
	return sessions, group, func() {}, nil
}

func (u *UseCase) extendPreviewTTL(ctx context.Context, active *domainenvironment.Environment, ttl time.Duration) error {
	expires := time.Now().Add(ttl)
	// Best effort: a node that cannot renew (older version, VM already gone)
	// must not fail the job; the row's expiry still drives the reaper.
	if err := u.ecosystems.Renew(ctx, ecosystem.EcosystemRef(active.ID), ttl); err != nil {
		slog.WarnContext(ctx, "environment ttl not renewed on the node", "environment", active.ID, "err", err)
	}
	active.ExpiresAt = &expires
	if err := u.environments.Update(ctx, *active); err != nil {
		return fmt.Errorf("extend environment ttl: %w", err)
	}
	return nil
}

func (u *UseCase) previewTTL(ctx context.Context, organizationID string) (time.Duration, error) {
	const fallback = 24 * time.Hour
	if u.runtimeSettings == nil {
		return fallback, nil
	}
	settings, err := u.runtimeSettings.Get(ctx, organizationID)
	if err != nil {
		return 0, fmt.Errorf("get organization runtime settings: %w", err)
	}
	return settings.PreviewTTL(fallback), nil
}

func (u *UseCase) bootstrapLegacyWorkspaces(ctx context.Context, jobID, ticketID string, resolved *proclib.Resolved, branchName string) ([]*proclib.Session, agentlooptools.Units, func(), error) {
	purpose := ticket.Purpose("")
	if resolved.Ticket != nil {
		purpose = resolved.Ticket.Purpose
	}

	// Every spec before anything boots. Pure computation, so a spec that cannot be
	// built fails with nothing running — which matters because Provision is
	// all-or-nothing and there is no half-built group to unwind.
	decl := u.ecosystems.Declaration()
	units := make([]ecosystem.Unit, 0, len(resolved.Workspaces))
	for _, ws := range resolved.Workspaces {
		units = append(units, u.executionUnitFor(jobID, ticketID, ws, branchName, decl))
	}

	spec := ecosystem.Spec{Name: jobID, Units: units}
	if decl.Supports(ecosystem.CapLabels) {
		spec.Labels = map[string]string{"naoki.job_id": jobID, "naoki.phase": "execution"}
	}
	provisioned, err := u.ecosystems.Provision(ctx, spec)
	if err != nil {
		if provisioned.Ref != "" {
			_ = u.ecosystems.Destroy(ctx, provisioned.Ref)
		}
		return nil, nil, nil, err
	}
	release := func() { _ = u.ecosystems.Destroy(ctx, provisioned.Ref) }
	host := agentlooptools.NewHost(u.ecosystems, agentlooptools.Snapshot(provisioned))

	// Setting each workspace up is independent and slow — clone, branch, SETUP — so
	// it still runs concurrently. Booting no longer does.
	type result struct {
		sess *proclib.Session
		err  error
	}
	results := make([]result, len(resolved.Workspaces))
	var wg sync.WaitGroup
	for i, env := range resolved.Workspaces {
		// One check, not two: the host resolves against the same units Provision
		// reported, so a name missing from one is missing from the other. A mutation
		// showed the first of the two guards could never fire on its own.
		booted, ok := provisioned.Unit(env.ShortName)
		wsEnv, reachable := host.ResolveWorkspace(env.ShortName)
		if !ok || !reachable {
			release()
			return nil, nil, nil, fmt.Errorf("%s: the provisioned ecosystem has no unit by that name", env.ShortName)
		}
		wg.Add(1)
		go func(idx int, ws interfaces.ExecWorkspace, booted ecosystem.ProvisionedUnit, exec unit.Executor) {
			defer wg.Done()
			sess, err := u.setUpOne(ctx, ticketID, ws, booted, exec, branchName, purpose)
			results[idx] = result{sess: sess, err: err}
		}(i, env, booted, wsEnv)
	}
	wg.Wait()

	var firstErr error
	sessions := make([]*proclib.Session, 0, len(resolved.Workspaces))
	for _, res := range results {
		if res.sess != nil {
			sessions = append(sessions, res.sess)
		}
		if res.err != nil && firstErr == nil {
			firstErr = res.err
		}
	}
	if firstErr != nil {
		release()
		return nil, nil, nil, firstErr
	}
	// This path boots the workspaces, so this path tears them down. The preview path
	// returns a no-op instead, and that difference used to be hidden behind one
	// Disconnect() call that meant opposite things.
	return sessions, agentlooptools.Snapshot(provisioned), release, nil
}

// executionUnitFor builds one workspace's unit spec. Pure: no I/O, so the whole set
// is known before anything boots.
//
// The keep-alive command and the labels are asked for only when the driver declares
// them, which is the same rule the preview path follows and for the same reason: a
// field a driver cannot carry must be refused out loud or not sent at all, never
// dropped on the way.
func (u *UseCase) executionUnitFor(
	jobID, ticketID string,
	env interfaces.ExecWorkspace,
	branchName string,
	decl ecosystem.Declaration,
) ecosystem.Unit {
	repoKey := env.Owner + "/" + env.Name
	spec := proclib.ExecutionBootConfig(jobID, repoKey, env)
	spec.Limits = limits.ForDriver(spec.Limits, decl)
	envshared.ApplyMetaEnv(spec.Env, envshared.MetaEnvInput{
		TicketID:   ticketID,
		BranchBase: env.Branch,
		BranchHead: branchName,
	})
	spec.Name = env.ShortName
	if !decl.Supports(ecosystem.CapBootCommand) {
		// Only WorkingDir, because ExecutionBootConfig sets no Command: the execution
		// image keeps itself alive, the way real NAOKIFILEs do it with IMAGE.CMD. A
		// mutation showed the Command line here was dead, so it is gone rather than
		// left as reassurance.
		spec.WorkingDir = ""
	}
	if !decl.Supports(ecosystem.CapLabels) {
		spec.Labels = nil
	}
	return spec
}

// setUpOne does everything that happens to one workspace after it is up: clear the
// ephemeral mount, clone, materialize the branch, run SETUP. It takes an executor
// and a provisioned unit, because none of that provisions anything.
func (u *UseCase) setUpOne(
	ctx context.Context,
	ticketID string,
	env interfaces.ExecWorkspace,
	booted ecosystem.ProvisionedUnit,
	wsEnv unit.Executor,
	branchName string,
	purpose ticket.Purpose,
) (*proclib.Session, error) {
	repoKey := env.Owner + "/" + env.Name
	meta := envshared.MetaEnvInput{
		TicketID:   ticketID,
		BranchBase: env.Branch,
		BranchHead: branchName,
	}

	cloneURL, err := env.Provider.InstallationCloneURL(ctx, env.Owner, env.Name)
	if err != nil {
		return nil, fmt.Errorf("%s: mint clone url: %w", repoKey, err)
	}
	if res, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", "rm -rf /workspace/* /workspace/.[!.]* /workspace/..?* 2>/dev/null || true"},
		"/",
	); err != nil {
		return nil, fmt.Errorf("%s: clear workspace mount: %w", repoKey, err)
	} else if res.ExitCode != 0 {
		return nil, fmt.Errorf("%s: clear workspace mount exit %d: %s",
			repoKey, res.ExitCode, strings.TrimSpace(res.Stderr))
	}

	if err := execlib.BootstrapWorkspace(ctx, wsEnv, repoKey, env.Branch, cloneURL, branchName, ""); err != nil {
		return nil, err
	}
	if purpose != ticket.PurposeInvestigation {
		if err := execlib.MaterializeRemoteBranch(ctx, wsEnv, repoKey, branchName, ""); err != nil {
			return nil, err
		}
		if err := u.ensureExecutionPR(ctx, env, branchName); err != nil {
			return nil, err
		}
	}

	baseSHA, err := proclib.HeadSHA(ctx, wsEnv)
	if err != nil {
		return nil, fmt.Errorf("%s: read base sha: %w", repoKey, err)
	}

	if setup, ok := env.Naoki.Workflows.Scripts[naokifile.SetupScriptName]; ok {
		setupCtx, cancel := context.WithTimeout(ctx, env.Naoki.MergedWorkflowsEnvironment().ResolvedTimeout())
		stepOut, setupErr := u.shellUC.Execute(setupCtx, shellsteps.Command{
			Pod:          wsEnv,
			WorkingDir:   agentlooptools.WorkspacePath,
			Script:       setup,
			Logger:       tracing.LoggerFromContext(ctx, u.log),
			SecretValues: env.Env.SecretValues,
			EnvValues:    envshared.EnvValuesWithMeta(env.Env.EnvValues, meta),
		})
		cancel()
		if setupErr != nil {
			return nil, fmt.Errorf("%s: setup: %w", repoKey, setupErr)
		}
		if stepOut.ExitCode != 0 {
			return nil, fmt.Errorf("%s: setup exit %d: %s", repoKey, stepOut.ExitCode, strings.TrimSpace(stepOut.LastStderr))
		}
	}

	return &proclib.Session{
		Env: env,
		// Face and Ref come from the provisioned unit. They used to be read back off
		// the pod handle with Key() and Ref(); an executor knows neither, and leaving
		// them empty would have silently emptied the prompt's workspace catalog,
		// which reads Face.
		Face:       booted.Name,
		Ref:        string(booted.Ref),
		Pod:        wsEnv,
		BranchName: branchName,
		BaseSHA:    baseSHA,
	}, nil
}

func (u *UseCase) ensureExecutionPR(ctx context.Context, env interfaces.ExecWorkspace, branchName string) error {
	if env.Provider == nil {
		return fmt.Errorf("%s/%s: ensure PR: vcs provider missing", env.Owner, env.Name)
	}
	base := strings.TrimSpace(env.Branch)
	if base == "" {
		base = "main"
	}
	_, err := ensurepr.Ensure(ctx, env.Provider, ensurepr.Input{
		Owner:      env.Owner,
		Repo:       env.Name,
		HeadBranch: branchName,
		BaseBranch: base,
		Title:      fmt.Sprintf("[naoki] %s", branchName),
		Body:       "Naoki execution branch for this ticket. Work in progress — the platform updates this PR as work lands.",
	})
	if err != nil {
		return fmt.Errorf("%s/%s: ensure PR: %w", env.Owner, env.Name, err)
	}
	return nil
}

type capturedOutcomes struct {
	attempt       ticketexecution.Attempt
	outcomes      []ticketexecution.WorkspaceOutcome
	publishRoutes []WorkspacePublishRoute
	finalMessage  string
}

func (u *UseCase) captureOutcomes(ctx context.Context, jobID, ticketID string, purpose ticket.Purpose,
	att ticketexecution.Attempt, sessions []*proclib.Session, finalMessage string,
) capturedOutcomes {
	out := capturedOutcomes{
		attempt:       att,
		finalMessage:  finalMessage,
		outcomes:      make([]ticketexecution.WorkspaceOutcome, 0, len(sessions)),
		publishRoutes: make([]WorkspacePublishRoute, 0, len(sessions)),
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{ticketID}, JobID: jobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionCapturingChanges,
	})

	var pushedPhase bool
	for _, s := range sessions {
		cap := proclib.CaptureSession(ctx, purpose, att, s, out.finalMessage)
		if cap.UncommittedSample != "" {
			dirtyFiles, paths := proclib.PorcelainDirtySummary(cap.UncommittedSample)
			u.log.Log(domainlog.NewWarn("execution succeeded with uncommitted workspace changes",
				domainlog.Fields("job_id", att.JobID, "ticket_id", ticketID,
					"workspace", s.Env.ShortName, "head_sha", cap.Outcome.HeadSHA, "base_sha", cap.Outcome.BaseSHA,
					"dirty_files", dirtyFiles, "paths", paths)))
		}
		if cap.TryPush && !pushedPhase {
			_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
				TicketIDs: []string{ticketID}, JobID: jobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionPushingChanges,
			})
			pushedPhase = true
		}
		if cap.PushErr != nil {
			u.log.Log(domainlog.NewWarn("execution push failed",
				domainlog.Fields("workspace", s.Env.ShortName, "branch", s.BranchName, "err", cap.PushErr)))
		}

		out.finalMessage = cap.FinalMessage
		out.outcomes = append(out.outcomes, cap.Outcome)
		out.publishRoutes = append(out.publishRoutes, cap.Route)
	}
	return out
}

func (u *UseCase) gateResponse(cmd Command, resolved *proclib.Resolved, gate *interfaces.PreflightFailure) Response {
	purpose := ticket.PurposeImplementation
	if resolved != nil && resolved.Ticket != nil {
		purpose = resolved.Ticket.Purpose
	}
	return Response{
		JobID:         cmd.JobID,
		Attempt:       proclib.GateFailedAttempt(cmd.JobID, cmd.TicketID, gate),
		FinalMessage:  gate.Note,
		TicketPurpose: purpose,
	}
}

func (u *UseCase) postRunningFailure(jobID string, purpose ticket.Purpose, att ticketexecution.Attempt,
	reason ticketexecution.StoppedReason, note string, outcomes []ticketexecution.WorkspaceOutcome,
) Response {
	att = proclib.MarkAttemptFailed(att, reason, note)
	u.log.Log(domainlog.NewWarn("execution attempt failed post-RUNNING",
		domainlog.Fields("job_id", att.JobID, "ticket_id", att.TicketID, "reason", reason, "note", note)))
	return Response{
		JobID: jobID, Attempt: att, Outcomes: outcomes, FinalMessage: note, TicketPurpose: purpose,
	}
}

func (u *UseCase) buildResponse(jobID string, purpose ticket.Purpose, built capturedOutcomes) Response {
	return Response{
		JobID:         jobID,
		Attempt:       built.attempt,
		Outcomes:      built.outcomes,
		PublishRoutes: built.publishRoutes,
		FinalMessage:  built.finalMessage,
		TicketPurpose: purpose,
	}
}
