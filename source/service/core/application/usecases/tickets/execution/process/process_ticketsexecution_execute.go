package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/library/tracing"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agentlooptools "naokiagents/service/core/application/library/tools"
	ticketloop "naokiagents/service/core/application/library/agentloop/ticketloop"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	execrepo "naokiagents/service/core/application/usecases/tickets/execution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/execution/process/library"
	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.JobID == "" {
		return Result{}, errors.New("processexecution: JobID is required")
	}
	if cmd.TicketID == "" {
		return Result{}, errors.New("processexecution: TicketID is required")
	}

	resolved, gate, err := u.preflight(ctx, cmd.JobID, cmd.TicketID)
	if err != nil {
		return Result{}, err
	}
	if gate != nil {
		tracing.LoggerFromContext(ctx, u.log).Log(domainlog.NewWarn("execution preflight gate failed",
			domainlog.Fields("job_id", cmd.JobID, "ticket_id", cmd.TicketID, "reason", gate.Reason, "note", gate.Note)))
		return u.gateResult(cmd, resolved, gate), nil
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionOpeningAttempt,
	})
	att, err := u.openAttempt(ctx, resolved, cmd.JobID)
	if err != nil {
		return Result{}, err
	}

	branch := proclib.BranchName(cmd.TicketID)
	sessions, group, err := u.bootstrapWorkspaces(ctx, cmd.JobID, cmd.TicketID, resolved, branch)
	if err != nil {
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonSetupFailed, err.Error(), nil), nil
	}
	defer func() { _ = group.Disconnect() }()

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionEnteringAgentLoop,
	})
	if u.loop == nil {
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, "agent loop is not configured", out), nil
	}

	host := agentlooptools.NewHost(group)
	summary := u.evaluationSummary(ctx, cmd.TicketID, cmd.EvaluationRef)
	catalog := proclib.WorkspaceCatalog(sessions)
	loopEvents := ticketloop.BroadcastRunEvents(u.broadcast, []string{cmd.TicketID}, cmd.JobID, string(job.KindExecution))
	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: proclib.BuildExecutionConversation(resolved.Ticket, summary, catalog),
		Tools:        proclib.ExecutionLoopTools(host, u.webSearch, u.webFetch),
		LLMClient:    u.llm,
		Events:       &loopEvents,
	})
	if err != nil {
		out := proclib.OutcomesAtBase(att.ID, sessions, branch)
		return u.postRunningFailure(cmd.JobID, resolved.Ticket.Purpose, att,
			ticketexecution.StoppedReasonProviderError, fmt.Sprintf("loop: %v", err), out), nil
	}

	att = proclib.ApplyLoopMetrics(att, loopRes)
	return u.buildResult(cmd.JobID, resolved.Ticket.Purpose, u.captureOutcomes(ctx,
		cmd.JobID, cmd.TicketID, resolved.Ticket.Purpose, att, sessions, loopRes.FinalMessage,
	)), nil
}

func (u *UseCase) preflight(ctx context.Context, jobID, ticketID string) (*proclib.Resolved, *proclib.GateFailure, error) {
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

	envOverrides, err := u.listProjectEnvs(ctx, r.ProjectID)
	if err != nil {
		return r, nil, fmt.Errorf("project envs: %w", err)
	}

	r.Workspaces = make([]proclib.WorkspaceEnv, 0, len(repoLinks))
	for _, row := range repoLinks {
		link, repo := row.Link, row.Repository
		owner, name, err := execrepo.SplitFullName(repo.FullName)
		if err != nil {
			return r, nil, fmt.Errorf("link %s: %w", link.ID, err)
		}
		ws := proclib.WorkspaceEnv{
			Repo:      repo,
			Owner:     owner,
			Name:      name,
			ShortName: name,
		}
		ws.Branch = link.DefaultBranch
		if ws.Branch == "" {
			ws.Branch = "main"
		}

		inst, err := u.installations.GetByID(ctx, repo.InstallationID)
		if err != nil {
			return r, nil, fmt.Errorf("get installation %s: %w", repo.InstallationID, err)
		}
		if inst == nil {
			return r, nil, fmt.Errorf("installation %s not found", repo.InstallationID)
		}
		provider, err := u.vcs.ForInstallation(ctx, inst.InstallationRID)
		if err != nil {
			return r, nil, fmt.Errorf("vcs provider: %w", err)
		}
		ws.Provider = provider
		ws.InstallationRID = inst.InstallationRID

		build, err := u.imageBuilds.GetLatest(ctx, repo.ID)
		if err != nil {
			return r, nil, fmt.Errorf("repo image lookup %s: %w", repo.FullName, err)
		}
		if build == nil || build.Status != repoimagebuild.StatusSucceeded || build.Digest == "" {
			return r, &proclib.GateFailure{
				Reason: ticketexecution.StoppedReasonNoRepoImage,
				Note:   fmt.Sprintf("no succeeded repo image build for %s", repo.FullName),
			}, nil
		}
		ws.Build = build

		nfBytes, err := u.naokifileRes.Resolve(ctx, repo.ID)
		if err != nil {
			return r, &proclib.GateFailure{
				Reason: ticketexecution.StoppedReasonSetupFailed,
				Note:   fmt.Sprintf("resolve naokifile for %s: %v", repo.FullName, err),
			}, nil
		}
		parsed, err := u.naokifilePars.Parse(ctx, nfBytes.Content)
		if err != nil {
			return r, &proclib.GateFailure{
				Reason: ticketexecution.StoppedReasonSetupFailed,
				Note:   fmt.Sprintf("parse naokifile for %s: %v", repo.FullName, err),
			}, nil
		}
		ws.Naoki = parsed.Naokifile

		envRes, err := u.envResolver.ResolveRuntime(ctx, resolveenv.ResolveRuntimeInput{
			ProjectID:       r.ProjectID,
			Image:           ws.Naoki.Image,
			Runtime:         ws.Naoki.Workflows.Runtime,
			PerJobOverrides: envOverrides,
		})
		if err != nil {
			return r, nil, fmt.Errorf("resolve runtime env for %s: %w", repo.FullName, err)
		}
		if len(envRes.UnresolvedRefs) > 0 || len(envRes.UnboundEnvVars) > 0 {
			return r, &proclib.GateFailure{
				Reason: ticketexecution.StoppedReasonSetupFailed,
				Note: fmt.Sprintf("awaiting_configuration for %s: missing_secrets=%v unbound_envs=%v",
					repo.FullName, envRes.UnresolvedRefs, envRes.UnboundEnvVars),
			}, nil
		}
		ws.Env = envRes

		r.Workspaces = append(r.Workspaces, ws)
	}

	return r, nil, nil
}

func (u *UseCase) listProjectEnvs(ctx context.Context, projectID string) (map[string]string, error) {
	envs, err := u.projectEnvs.ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(envs))
	for _, e := range envs {
		out[e.Name] = e.Value
	}
	return out, nil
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
	if _, err := u.ticketMove.Move(ctx, resolved.OrganizationID, resolved.Ticket.ID, ticket.MoveCommand{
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
	if evaluationRef == nil || strings.TrimSpace(*evaluationRef) == "" || u.events == nil {
		return ""
	}
	ev, err := u.events.GetByID(ctx, *evaluationRef)
	if err != nil || ev == nil {
		return ""
	}
	if ev.Kind != ticketevent.KindEvaluated || ev.TicketID != ticketID {
		return ""
	}
	var row ticket.Evaluation
	if err := json.Unmarshal(ev.Payload, &row); err != nil {
		return ""
	}
	return strings.TrimSpace(row.Summary)
}

func (u *UseCase) bootstrapWorkspaces(ctx context.Context, jobID, ticketID string, resolved *proclib.Resolved, branchName string) ([]*proclib.Session, output.EnvironmentsGroup, error) {
	if u.envProvider == nil {
		return nil, nil, fmt.Errorf("environments provider not configured")
	}
	group := u.envProvider.NewGroup()

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{ticketID}, JobID: jobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionBootingWorkspaces,
	})

	type result struct {
		sess *proclib.Session
		err  error
	}
	results := make([]result, len(resolved.Workspaces))
	var wg sync.WaitGroup
	for i, env := range resolved.Workspaces {
		wg.Add(1)
		go func(idx int, ws proclib.WorkspaceEnv) {
			defer wg.Done()
			sess, err := u.bootOne(ctx, jobID, group, ws, branchName)
			results[idx] = result{sess: sess, err: err}
		}(i, env)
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
		_ = group.Disconnect()
		return nil, nil, firstErr
	}
	return sessions, group, nil
}

func (u *UseCase) bootOne(ctx context.Context, jobID string, group output.EnvironmentsGroup, env proclib.WorkspaceEnv, branchName string) (*proclib.Session, error) {
	repoKey := env.Owner + "/" + env.Name

	cloneURL, err := env.Provider.InstallationCloneURL(ctx, env.Owner, env.Name)
	if err != nil {
		return nil, fmt.Errorf("%s: mint clone url: %w", repoKey, err)
	}

	envVars := make(map[string]string, len(env.Env.EnvValues)+len(env.Env.SecretValues))
	maps.Copy(envVars, env.Env.EnvValues)
	maps.Copy(envVars, env.Env.SecretValues)

	rtLim := env.Naoki.Workflows.Runtime.ResolvedLimits()
	wsEnv, err := group.Boot(ctx, env.ShortName, output.EnvironmentConfig{
		Image: execrepo.ImageRef(u.cfg.ImageRefHost, u.cfg.ImageRefRepo, env.Build.Digest),
		Mounts: []output.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		WorkingDir: agentlooptools.WorkspacePath,
		Env:        envVars,
		Resources: output.ResourceLimits{
			CPUCores:    rtLim.CPUCores,
			MemoryBytes: rtLim.MemoryBytes,
		},
		NetworkMode: output.NetworkBridge,
		JobID:       jobID,
		Labels: map[string]string{
			"naoki.job_id":    jobID,
			"naoki.repo_key":  repoKey,
			"naoki.workspace": env.ShortName,
			"naoki.phase":     "execution",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("%s: workspace bootstrap: %w", repoKey, err)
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

	cloneRes, err := wsEnv.Exec(ctx,
		[]string{"git", "clone", "--depth=1", "--branch", env.Branch, cloneURL, agentlooptools.WorkspacePath},
		"/")
	if err != nil {
		return nil, fmt.Errorf("%s: clone: %w", repoKey, err)
	}
	if cloneRes.ExitCode != 0 {
		return nil, fmt.Errorf("%s: clone exit %d: %s", repoKey, cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr))
	}

	if err := proclib.CheckoutBranch(ctx, wsEnv, repoKey, branchName); err != nil {
		return nil, err
	}

	baseSHA, err := proclib.HeadSHA(ctx, wsEnv)
	if err != nil {
		return nil, fmt.Errorf("%s: read base sha: %w", repoKey, err)
	}

	if setup, ok := env.Naoki.Workflows.Scripts[naokifile.SetupScriptName]; ok {
		setupCtx, cancel := context.WithTimeout(ctx, env.Naoki.Workflows.Runtime.ResolvedTimeout())
		stepOut, setupErr := u.shellUC.Execute(setupCtx, posix_shell_steps.Command{
			Environment:  wsEnv,
			WorkingDir:   agentlooptools.WorkspacePath,
			Steps:        setup.Steps,
			Logger:       tracing.LoggerFromContext(ctx, u.log),
			SecretValues: env.Env.SecretValues,
			EnvValues:    env.Env.EnvValues,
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
		Env:         env,
		Environment: wsEnv,
		BranchName:  branchName,
		BaseSHA:     baseSHA,
	}, nil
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
		diff, headSHA := proclib.CaptureDiff(ctx, s.Environment, s.BaseSHA)
		wo := ticketexecution.WorkspaceOutcome{
			AttemptID:    att.ID,
			RepositoryID: s.Env.Repo.ID,
			BranchName:   s.BranchName,
			BaseSHA:      s.BaseSHA,
			HeadSHA:      headSHA,
			Diff:         diff,
		}
		if wo.HeadSHA == "" {
			wo.HeadSHA = s.BaseSHA
		}

		msg := out.finalMessage
		if att.Status == ticketexecution.StatusSucceeded && purpose != ticket.PurposeInvestigation {
			if dirty, sample := proclib.WorkspaceDirtySample(ctx, s.Environment); dirty {
				u.log.Log(domainlog.NewWarn("execution succeeded with uncommitted workspace changes",
					domainlog.Fields("job_id", att.JobID, "ticket_id", ticketID,
						"workspace", s.Env.ShortName, "head_sha", wo.HeadSHA, "base_sha", wo.BaseSHA, "sample", sample)))
				warning := fmt.Sprintf("WARNING [%s]: agent called done with uncommitted changes; these will not ship.\n%s",
					s.Env.ShortName, sample)
				msg = proclib.AppendNote(msg, warning)
			}
		}

		if att.Status == ticketexecution.StatusSucceeded && wo.HasDelta() {
			if !pushedPhase {
				_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
					TicketIDs: []string{ticketID}, JobID: jobID, JobKind: string(job.KindExecution), Action: broadcastutil.ActionPushingChanges,
				})
				pushedPhase = true
			}
			if perr := proclib.PushBranch(ctx, s.Environment, s.BranchName); perr != nil {
				u.log.Log(domainlog.NewWarn("execution push failed",
					domainlog.Fields("workspace", s.Env.ShortName, "branch", s.BranchName, "err", perr)))
				note := fmt.Sprintf("push failed for %s: %v", s.Env.ShortName, perr)
				msg = proclib.AppendNote(msg, note)
				wo.HeadSHA = wo.BaseSHA
			}
		}

		out.finalMessage = msg
		out.outcomes = append(out.outcomes, wo)
		out.publishRoutes = append(out.publishRoutes, WorkspacePublishRoute{
			RepositoryID:   s.Env.Repo.ID,
			RepoKey:        s.Env.Owner + "/" + s.Env.Name,
			BaseBranch:     s.Env.Branch,
			InstallationID: s.Env.InstallationRID,
		})
	}
	return out
}

func (u *UseCase) gateResult(cmd Command, resolved *proclib.Resolved, gate *proclib.GateFailure) Result {
	purpose := ticket.PurposeImplementation
	if resolved != nil && resolved.Ticket != nil {
		purpose = resolved.Ticket.Purpose
	}
	return Result{
		JobID:         cmd.JobID,
		Attempt:       proclib.GateFailedAttempt(cmd.JobID, cmd.TicketID, gate),
		FinalMessage:  gate.Note,
		TicketPurpose: purpose,
	}
}

func (u *UseCase) postRunningFailure(jobID string, purpose ticket.Purpose, att ticketexecution.Attempt,
	reason ticketexecution.StoppedReason, note string, outcomes []ticketexecution.WorkspaceOutcome,
) Result {
	att = proclib.MarkAttemptFailed(att, reason, note)
	u.log.Log(domainlog.NewWarn("execution attempt failed post-RUNNING",
		domainlog.Fields("job_id", att.JobID, "ticket_id", att.TicketID, "reason", reason, "note", note)))
	return Result{
		JobID: jobID, Attempt: att, Outcomes: outcomes, FinalMessage: note, TicketPurpose: purpose,
	}
}

func (u *UseCase) buildResult(jobID string, purpose ticket.Purpose, built capturedOutcomes) Result {
	return Result{
		JobID:         jobID,
		Attempt:       built.attempt,
		Outcomes:      built.outcomes,
		PublishRoutes: built.publishRoutes,
		FinalMessage:  built.finalMessage,
		TicketPurpose: purpose,
	}
}
