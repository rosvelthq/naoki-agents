package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	ticketloop "naokiagents/service/core/application/library/agentloop/ticketloop"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/promptresolver"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/library"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Execute is the entry point. See type doc for the pipeline.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.JobID == "" {
		return Response{}, errors.New("processevaluation: JobID is required")
	}
	// v1: a single primary ticket per evaluation. Plural commands are
	// reserved for follow-up evaluations after a CodeReview blocker
	// where prior context already exists; that path is plan-05+.
	if len(cmd.TicketIDs) != 1 {
		return Response{}, fmt.Errorf("processevaluation: v1 expects exactly one ticket, got %d", len(cmd.TicketIDs))
	}

	primary, err := u.tickets.GetByID(ctx, cmd.TicketIDs[0])
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if primary == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketIDs[0])
	}
	if primary.IsInteractive() {
		return Response{}, fmt.Errorf("%w: ticket %s", ticket.ErrPipelineNotAllowed, primary.ID)
	}

	tracker, err := u.trackers.GetByID(ctx, primary.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("tracker not found: %s", primary.TicketTrackerID)
	}

	if u.ticketMove != nil {
		evaluating := ticket.AgenticEvaluating
		if _, err := u.ticketMove.Move(ctx, primary.ID, ticket.MoveCommand{
			Status:    ticket.StatusToDo,
			Substatus: string(ticket.StatusToDo),
			Agentic:   &evaluating,
			Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindEvaluation)},
			Reason:    "evaluation job started",
		}); err != nil {
			return Response{}, fmt.Errorf("ticket %s: move evaluating: %w", primary.ID, err)
		}
	}

	if len(cmd.TicketIDs) > 0 {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: cmd.TicketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation), Action: broadcastutil.ActionResolvingTopology,
		})
	}

	topo, err := proclib.ResolveTopology(
		ctx,
		primary,
		u.trackers,
		u.links,
		u.installations,
		u.imageBuilds,
	)
	if err != nil {
		return Response{}, err
	}

	if u.envProvider == nil {
		return Response{}, errors.New("processevaluation: environments provider not configured")
	}
	group := u.envProvider.NewGroup()
	defer func() { _ = group.Disconnect() }()

	inventories, err := u.prepareEnvironments(ctx, cmd, group, topo.Repos)
	if err != nil {
		return Response{}, err
	}

	if len(cmd.TicketIDs) > 0 {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: cmd.TicketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation), Action: broadcastutil.ActionEnteringAgentLoop,
		})
	}
	evals, err := u.runAgent(ctx, primary, inventories, cmd)
	if err != nil {
		return Response{}, err
	}

	repoKeys := make([]string, 0, len(topo.Repos))
	for _, r := range topo.Repos {
		repoKeys = append(repoKeys, r.Key())
	}

	return Response{
		JobID:    cmd.JobID,
		Tickets:  evals,
		RepoKeys: repoKeys,
	}, nil
}

func (u *UseCase) prepareEnvironments(ctx context.Context, cmd Command, group output.EnvironmentsGroup, repos []proclib.ResolvedRepo) (
	[]proclib.RepoInventory, error,
) {
	if len(cmd.TicketIDs) > 0 {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: cmd.TicketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation), Action: broadcastutil.ActionPreparingWorkspaces,
		})
	}
	var invs []proclib.RepoInventory

	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		provider, err := u.vcs.ForInstallation(ctx, repo.InstallationID)
		if err != nil {
			return nil, fmt.Errorf("repo %s: resolve provider: %w", repo.Key(), err)
		}
		cloneURL, err := provider.InstallationCloneURL(ctx, repo.Owner, repo.Name)
		if err != nil {
			return nil, fmt.Errorf("repo %s: mint clone url: %w", repo.Key(), err)
		}

		key := proclib.SanitizeRepoKey(repo.Name)
		wsEnv, err := group.Boot(ctx, key, output.EnvironmentConfig{
			Image:       repo.ImageDigest,
			Mounts:      []output.Mount{{Path: "/workspace", Ephemeral: true}},
			WorkingDir:  "/workspace",
			Env:         map[string]string{"GIT_TERMINAL_PROMPT": "0"},
			NetworkMode: output.NetworkBridge,
			JobID:       cmd.JobID,
			Labels: map[string]string{
				"naoki.job_id":    cmd.JobID,
				"naoki.repo_key":  repo.Key(),
				"naoki.workspace": key,
				"naoki.phase":     "evaluation",
			},
		})
		if err != nil {
			return nil, fmt.Errorf("repo %s: workspace bootstrap: %w", repo.Key(), err)
		}
		if err := proclib.EnsureVCSToolInstalled(ctx, wsEnv); err != nil {
			return nil, fmt.Errorf("repo %s: %w", repo.Key(), err)
		}

		branchName := execlib.BranchName(cmd.TicketIDs[0])
		if err := execlib.BootstrapWorkspace(ctx, wsEnv, repo.Key(), repo.DefaultBranch, cloneURL, branchName, ""); err != nil {
			return nil, err
		}

		stepOut, runErr := u.shellUC.Execute(ctx, shellsteps.Command{
			Environment: wsEnv,
			WorkingDir:  "/workspace",
			Script:      naokifile.Script{{Kind: naokifile.ActionRun, Run: proclib.EvalScript}},
		})
		if runErr != nil {
			return nil, fmt.Errorf("repo %s: inventory: %w", repo.Key(), runErr)
		}
		if stepOut.ExitCode != 0 {
			return nil, fmt.Errorf("repo %s: inventory exit %d: %s",
				repo.Key(), stepOut.ExitCode, strings.TrimSpace(stepOut.LastStderr))
		}
		invs = append(invs, proclib.RepoInventory{Repo: repo, Inventory: stepOut.CombinedStdout})
	}
	return invs, nil
}

func (u *UseCase) runAgent(
	ctx context.Context,
	primary *ticket.Ticket,
	inventories []proclib.RepoInventory,
	cmd Command,
) ([]TicketEvaluation, error) {
	expectedTickets := cmd.TicketIDs
	user := proclib.BuildUserPrompt(primary, inventories, expectedTickets)
	if u.loop == nil {
		return nil, errors.New("agent loop is not configured")
	}
	if u.promptResolver == nil {
		return nil, errors.New("prompt resolver is not configured")
	}
	tracker, err := u.trackers.GetByID(ctx, primary.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return nil, fmt.Errorf("tracker not found: %s", primary.TicketTrackerID)
	}
	links, err := u.links.ListByProject(ctx, tracker.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("list repo links: %w", err)
	}
	linkIDs := make([]string, 0, len(links))
	for _, l := range links {
		linkIDs = append(linkIDs, l.ID)
	}
	agentID := ""
	if primary.AssignedAgentID != nil {
		agentID = *primary.AssignedAgentID
	}
	system, err := u.promptResolver.ResolveSystem(ctx, promptresolver.Input{
		AgentID:     agentID,
		ProjectID:   tracker.ProjectID,
		RepoLinkIDs: linkIDs,
		JobKind:     string(job.KindEvaluation),
	})
	if err != nil {
		return nil, fmt.Errorf("resolve system prompt: %w", err)
	}
	loopEvents := ticketloop.BroadcastRunEvents(u.broadcast, u.workerActivity, cmd.TicketIDs, cmd.JobID, string(job.KindEvaluation))
	jobScope := proclib.JobScopeFromTracker(tracker, primary.ID)
	naokiHost := naoki.NewEvalHost(jobScope, proclib.NaokiRepos(u.tickets, u.trackers, u.events, u.projects, u.log), naoki.EvalDeps{
		DependencyAnalyzer: u.dependencyAnalyzer,
	})
	tools := []agentloopsvc.Tool{
		proclib.SubmitEvaluationTool(expectedTickets),
		websearch.New(u.webSearch),
		webfetch.New(u.webFetch),
		virtualgiveup.New(),
	}
	tools = append(tools, naoki.NaokiEvalTools(naokiHost)...)
	if u.mcpProvider != nil && u.mcpServers != nil {
		tools = append(tools, mcp.Tools(u.mcpProvider, u.mcpServers, tracker.OrganizationID, tracker.ProjectID)...)
	}
	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{
			{Role: output.LLMRoleSystem, Content: system + "\n\n" + proclib.NaokiToolsPromptSection},
			{Role: output.LLMRoleUser, Content: user},
		},
		Tools:     tools,
		LLMClient: u.llm,
		Events:    &loopEvents,
		Usage: llmusage.Attribution{
			OrganizationID: tracker.OrganizationID,
			ProjectID:      tracker.ProjectID,
			TurnKind:       llmusage.TurnKindTicketEvaluation,
			PlateKind:      llmusage.PlateTicket,
			PlateID:        primary.ID,
			JobID:          cmd.JobID,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("llm: %w", err)
	}
	if loopRes.StopReason != agentloopsvc.StopDone {
		return nil, fmt.Errorf("evaluation loop stopped with %s: %s", loopRes.StopReason, strings.TrimSpace(loopRes.FinalMessage))
	}
	if strings.TrimSpace(loopRes.FinalMessage) == "" {
		return nil, errors.New("llm: empty completion")
	}
	evals, err := proclib.ParseEvaluation(loopRes.FinalMessage, expectedTickets)
	if err != nil {
		return nil, err
	}
	return evals, nil
}
