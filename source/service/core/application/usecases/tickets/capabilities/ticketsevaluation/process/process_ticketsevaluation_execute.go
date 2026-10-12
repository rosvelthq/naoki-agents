package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	ticketloop "naokiagents/service/core/application/library/agentloop/ticketloop"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/sessionworkspace"
	agentlooptools "naokiagents/service/core/application/library/tools"
	fsfindfiles "naokiagents/service/core/application/library/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/service/core/application/library/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/library/tools/namespaces/fs/readfile"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	environmentlifecycle "naokiagents/service/core/application/services/environments/environmentlifecycle"
	"naokiagents/service/core/application/services/promptresolver"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/library"
	evalpublish "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/publish/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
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

	if u.ecosystems == nil {
		return Response{}, errors.New("processevaluation: ecosystems service not configured")
	}
	if u.environments == nil || u.lifecycle == nil || u.envBoot == nil {
		return Response{}, errors.New("processevaluation: preview environment boot not configured")
	}

	prepared, err := u.prepareEnvironments(ctx, cmd, topo)
	if err != nil {
		return Response{}, err
	}

	if len(cmd.TicketIDs) > 0 {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: cmd.TicketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation), Action: broadcastutil.ActionEnteringAgentLoop,
		})
	}
	evals, err := u.runAgent(ctx, primary, prepared, cmd)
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

type preparedEval struct {
	inventories   []proclib.RepoInventory
	workspaceSeed string
	group         *sessionworkspace.Group
}

// seedRootListDir is the root list_dir seeder (overridable in unit tests).
var seedRootListDir = proclib.SeedRootListDir

func (u *UseCase) prepareEnvironments(ctx context.Context, cmd Command, topo proclib.ResolvedTopology) (
	preparedEval, error,
) {
	var out preparedEval
	if len(cmd.TicketIDs) > 0 {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: cmd.TicketIDs, JobID: cmd.JobID, JobKind: string(job.KindEvaluation), Action: broadcastutil.ActionPreparingWorkspaces,
		})
	}

	ticketID := cmd.TicketIDs[0]
	row, created, err := u.ensurePreviewEnvironment(ctx, topo, ticketID)
	if err != nil {
		if created && row != nil {
			_, _ = u.lifecycle.RequestTeardown(context.WithoutCancel(ctx), interfaces.EnvironmentTeardownRequest{
				EnvironmentID: row.ID,
			})
		}
		return out, err
	}
	if created {
		defer func() {
			if err == nil {
				return
			}
			// Best-effort: if prep fails after we provisioned, tear down so the
			// ticket is not stuck with an ERROR/BOOTING row blocking retry.
			_, _ = u.lifecycle.RequestTeardown(context.WithoutCancel(ctx), interfaces.EnvironmentTeardownRequest{
				EnvironmentID: row.ID,
			})
		}()
	}

	group := sessionworkspace.NewGroup(ticketID, u.environments)
	host := agentlooptools.NewHost(u.ecosystems, group)
	attached := resolveAll(host, group)
	if len(attached) == 0 {
		err = fmt.Errorf("environment %s has no attached workspaces", row.ID)
		return out, err
	}
	// Preview endpoints are keyed by NKI face (api/web/…), not repo short name.
	// Alias ShortName → face like execution so inventory/tools resolve either.
	for _, ws := range uniquePods(attached) {
		if err = proclib.EnsureVCSToolInstalled(ctx, ws.exec); err != nil {
			err = fmt.Errorf("ensure vcs: %w", err)
			return out, err
		}
	}
	if err = aliasReposOntoFaces(ctx, group, attached, topo.Repos); err != nil {
		return out, err
	}
	attached = resolveAll(host, group)

	eps, err := u.environments.ListEndpointsByEnvironmentID(ctx, row.ID)
	if err != nil {
		err = fmt.Errorf("list endpoints: %w", err)
		return out, err
	}

	repoRows := make([]proclib.RepoWorkspaceRow, 0, len(topo.Repos))
	var invs []proclib.RepoInventory
	for _, repo := range topo.Repos {
		if err = ctx.Err(); err != nil {
			return out, err
		}
		wsEnv, findErr := workspaceForRepo(attached, repo)
		if findErr != nil {
			err = fmt.Errorf("repo %s: %w", repo.Key(), findErr)
			return out, err
		}
		seed, seedErr := seedRootListDir(ctx, wsEnv.exec)
		if seedErr != nil {
			err = fmt.Errorf("repo %s: %w", repo.Key(), seedErr)
			return out, err
		}
		// The workdir was read off the pod's Spec, which this path always built with
		// agentlooptools.WorkspacePath. Same value, one less fiction.
		workdir := agentlooptools.WorkspacePath
		repoRows = append(repoRows, proclib.RepoWorkspaceRow{
			RepoKey: repo.Key(),
			Branch:  repo.DefaultBranch,
			Face:    wsEnv.name,
			Workdir: workdir,
			ListDir: seed,
		})
		invs = append(invs, proclib.RepoInventory{Repo: repo, Inventory: seed})
	}

	repoByRef := map[string]string{}
	for _, r := range repoRows {
		if ws, ok := attached[r.Face]; ok && ws.ref != "" {
			repoByRef[string(ws.ref)] = r.RepoKey
		}
	}
	services := make([]proclib.ServiceWorkspaceRow, 0, len(eps))
	for _, ep := range eps {
		if ep.ContainerName == "" {
			continue
		}
		services = append(services, proclib.ServiceWorkspaceRow{
			Name:    ep.ContainerName,
			Port:    ep.ContainerPort,
			RepoKey: repoByRef[ep.ContainerRef],
		})
	}

	if bumpErr := u.extendAgenticIdle(ctx, row); bumpErr != nil {
		err = bumpErr
		return out, err
	}
	out = preparedEval{
		inventories:   invs,
		workspaceSeed: proclib.FormatWorkspaceSeed(repoRows, services),
		group:         group,
	}
	return out, nil
}

// ensurePreviewEnvironment returns a RUNNING preview-class environment for the
// ticket. Boots synchronously (ProvisionBooting + boot.UseCase) so we do not
// deadlock on the same project lock_key as ENVIRONMENT_BOOT.
func (u *UseCase) ensurePreviewEnvironment(ctx context.Context, topo proclib.ResolvedTopology, ticketID string) (*domainenvironment.Environment, bool, error) {
	active, err := u.environments.GetActiveByTicketID(ctx, ticketID)
	if err != nil {
		return nil, false, fmt.Errorf("check active environment: %w", err)
	}
	if active != nil && active.Status == domainenvironment.StatusRunning {
		eps, err := u.environments.ListEndpointsByEnvironmentID(ctx, active.ID)
		if err != nil {
			return nil, false, fmt.Errorf("list endpoints: %w", err)
		}
		if len(eps) > 0 {
			return active, false, nil
		}
	}

	entry := topo.Repos[0]
	links, err := u.links.ListByProjectWithRepo(ctx, topo.ProjectID)
	if err != nil {
		return nil, false, fmt.Errorf("list repo links: %w", err)
	}
	repoID := ""
	for _, row := range links {
		if row.Repository.FullName == entry.Key() || strings.HasSuffix(row.Repository.FullName, "/"+entry.Name) {
			repoID = row.Repository.ID
			break
		}
	}
	if repoID == "" && len(links) > 0 {
		repoID = links[0].Repository.ID
	}

	row, err := u.lifecycle.ProvisionBooting(ctx, interfaces.EnvironmentProvisionRequest{
		OrganizationID: topo.OrganizationID,
		ProjectID:      topo.ProjectID,
		TicketID:       ticketID,
		RepositoryID:   repoID,
		Branch:         entry.DefaultBranch,
		ImageDigest:    entry.ImageDigest,
		CreatedBy:      "",
		TTL:            environmentlifecycle.AgenticIdleTTL,
	})
	if err != nil {
		return nil, false, fmt.Errorf("provision environment: %w", err)
	}

	if _, err := u.envBoot.Execute(ctx, bootenvironment.Command{EnvironmentID: row.ID}); err != nil {
		return row, true, fmt.Errorf("boot environment: %w", err)
	}
	fresh, err := u.environments.GetByID(ctx, row.ID)
	if err != nil {
		return row, true, fmt.Errorf("reload environment: %w", err)
	}
	if fresh == nil {
		return row, true, fmt.Errorf("environment disappeared after boot: %s", row.ID)
	}
	if fresh.Status != domainenvironment.StatusRunning {
		return fresh, true, fmt.Errorf("environment %s is %s after boot", fresh.ID, fresh.Status)
	}
	return fresh, true, nil
}

func (u *UseCase) extendAgenticIdle(ctx context.Context, row *domainenvironment.Environment) error {
	expires := time.Now().Add(environmentlifecycle.AgenticIdleTTL)
	// Best effort, as in ticket execution: renewal never fails the evaluation.
	if err := u.ecosystems.Renew(ctx, ecosystem.EcosystemRef(row.ID), environmentlifecycle.AgenticIdleTTL); err != nil {
		slog.WarnContext(ctx, "environment idle ttl not renewed on the node", "environment", row.ID, "err", err)
	}
	row.ExpiresAt = &expires
	if err := u.environments.Update(ctx, *row); err != nil {
		return fmt.Errorf("extend environment idle ttl: %w", err)
	}
	return nil
}

func workspaceForRepo(envs map[string]attachedWorkspace, repo proclib.ResolvedRepo) (attachedWorkspace, error) {
	candidates := []string{
		proclib.SanitizeRepoKey(repo.Name),
		repo.Name,
		strings.ToLower(repo.Name),
		repo.Key(),
		proclib.SanitizeRepoKey(repo.Key()),
		strings.ToLower(repo.Key()),
	}
	for _, k := range candidates {
		if e, ok := envs[k]; ok {
			return e, nil
		}
	}
	// One unique container (multi-face aliases share Ref): attribute to every linked repo.
	if pods := uniquePods(envs); len(pods) == 1 {
		return pods[0], nil
	}
	keys := make([]string, 0, len(envs))
	for k := range envs {
		keys = append(keys, k)
	}
	return attachedWorkspace{}, fmt.Errorf("no workspace matching repo %s (have %v)", repo.Key(), keys)
}

func uniquePods(envs map[string]attachedWorkspace) []attachedWorkspace {
	out := make([]attachedWorkspace, 0, len(envs))
	seen := make(map[string]struct{}, len(envs))
	for _, e := range envs {
		if e.ref == "" {
			continue
		}
		ref := string(e.ref)
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		out = append(out, e)
	}
	return out
}

type facePod struct {
	key string
	env attachedWorkspace
}

// aliasReposOntoFaces registers repo ShortName / owner/name onto the NKI face
// key for each unique container, matching execution's Alias(ShortName, ServiceName).
func aliasReposOntoFaces(
	ctx context.Context,
	group *sessionworkspace.Group,
	attached map[string]attachedWorkspace,
	repos []proclib.ResolvedRepo,
) error {
	if group == nil || len(attached) == 0 || len(repos) == 0 {
		return nil
	}
	uniques := make([]facePod, 0, len(attached))
	seenRef := make(map[string]struct{}, len(attached))
	for k, env := range attached {
		if env.ref == "" {
			continue
		}
		ref := string(env.ref)
		if _, ok := seenRef[ref]; ok {
			continue
		}
		seenRef[ref] = struct{}{}
		uniques = append(uniques, facePod{key: k, env: env})
	}

	for _, repo := range repos {
		primary, err := faceKeyForRepo(ctx, attached, uniques, repo)
		if err != nil {
			return fmt.Errorf("repo %s: %w", repo.Key(), err)
		}
		group.Alias(repo.Name, primary)
		group.Alias(strings.ToLower(repo.Name), primary)
		group.Alias(proclib.SanitizeRepoKey(repo.Name), primary)
		group.Alias(repo.Key(), primary)
		group.Alias(strings.ToLower(repo.Key()), primary)
		group.Alias(proclib.SanitizeRepoKey(repo.Key()), primary)
	}
	return nil
}

func faceKeyForRepo(
	ctx context.Context,
	attached map[string]attachedWorkspace,
	uniques []facePod,
	repo proclib.ResolvedRepo,
) (string, error) {
	if env, err := workspaceForRepo(attached, repo); err == nil && env.ref != "" {
		return env.name, nil
	}
	want := strings.ToLower(repo.Key())
	for _, u := range uniques {
		remote, ok := proclib.OriginRemote(ctx, u.env.exec)
		if !ok {
			continue
		}
		if strings.EqualFold(proclib.RepoKeyFromRemote(remote), want) {
			return u.key, nil
		}
	}
	keys := make([]string, 0, len(attached))
	for k := range attached {
		keys = append(keys, k)
	}
	return "", fmt.Errorf("no workspace matching repo %s (have %v)", repo.Key(), keys)
}

func (u *UseCase) runAgent(
	ctx context.Context,
	primary *ticket.Ticket,
	prepared preparedEval,
	cmd Command,
) ([]TicketEvaluation, error) {
	expectedTickets := cmd.TicketIDs
	user := proclib.BuildUserPrompt(primary, prepared.inventories, expectedTickets)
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
	systemParts := []string{system, proclib.NaokiToolsPromptSection}
	if seed := strings.TrimSpace(prepared.workspaceSeed); seed != "" {
		systemParts = append(systemParts, seed)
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
	if prepared.group != nil {
		wsHost := agentlooptools.NewHost(u.ecosystems, prepared.group)
		tools = append(tools,
			fsreadfile.New(wsHost),
			fslistdir.New(wsHost),
			fsfindfiles.New(wsHost),
			fsgrep.New(wsHost),
		)
	}
	tools = append(tools, naoki.NaokiEvalTools(naokiHost)...)
	if u.mcpProvider != nil && u.mcpServers != nil {
		tools = append(tools, mcp.Tools(u.mcpProvider, u.mcpServers, tracker.OrganizationID, tracker.ProjectID)...)
	}

	marker := ticketloop.RunMarker(cmd.JobLogID, cmd.JobID)
	started := time.Now().UTC()
	threadID, parentID, err := ticketloop.EnsureJobParent(ctx, u.tickets, u.broadcast, primary.ID, marker, "Evaluation at base")
	if err != nil {
		return nil, err
	}
	if merged := ticketloop.MergeBroadcastAndReplies(loopEvents, ticketloop.SystemReplyEvents(u.tickets, u.broadcast, primary.ID, threadID, parentID, tools)); merged != nil {
		loopEvents = *merged
	}

	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{
			{Role: output.LLMRoleSystem, Content: strings.Join(systemParts, "\n\n")},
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
	seal := func(body string) {
		_ = ticketloop.SealJobParent(ctx, u.tickets, u.broadcast, primary.ID, threadID, parentID, marker, body)
	}
	if err != nil {
		seal(formatEvalSeal(primary.Name, cmd.JobLogID, cmd.JobID, started, loopRes, err.Error()))
		return nil, fmt.Errorf("llm: %w", err)
	}
	if loopRes.StopReason != agentloopsvc.StopDone {
		note := fmt.Sprintf("evaluation loop stopped with %s: %s", loopRes.StopReason, strings.TrimSpace(loopRes.FinalMessage))
		seal(formatEvalSeal(primary.Name, cmd.JobLogID, cmd.JobID, started, loopRes, note))
		return nil, fmt.Errorf("%s", note)
	}
	if strings.TrimSpace(loopRes.FinalMessage) == "" {
		seal(formatEvalSeal(primary.Name, cmd.JobLogID, cmd.JobID, started, loopRes, "llm: empty completion"))
		return nil, errors.New("llm: empty completion")
	}
	evals, err := proclib.ParseEvaluation(loopRes.FinalMessage, expectedTickets)
	if err != nil {
		seal(formatEvalSeal(primary.Name, cmd.JobLogID, cmd.JobID, started, loopRes, err.Error()))
		return nil, err
	}
	seal(evalpublish.Format(primary.Name, evalpublish.FormatInput{
		JobLogID: cmd.JobLogID,
		JobID:    cmd.JobID,
		Tickets:  evals,
	}))
	return evals, nil
}

func formatEvalSeal(
	ticketTitle, jobLogID, jobID string,
	started time.Time,
	loopRes agentloopsvc.RunResult,
	note string,
) string {
	var b strings.Builder
	b.WriteString(ticketloop.RunMarker(jobLogID, jobID))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "### Naoki Evaluation — incomplete\n\n")
	if note != "" {
		fmt.Fprintf(&b, "**Note:** %s\n\n", strings.TrimSpace(note))
	}
	if !started.IsZero() {
		d := time.Since(started).Round(time.Second)
		if d < time.Second {
			d = time.Second
		}
		fmt.Fprintf(&b, "**Duration:** %s\n", d)
	}
	if loopRes.IterationCount > 0 {
		fmt.Fprintf(&b, "**Iterations:** %d\n", loopRes.IterationCount)
	}
	if loopRes.StopReason != "" {
		fmt.Fprintf(&b, "**Stop:** %s\n", loopRes.StopReason)
	}
	fmt.Fprintf(&b, "\n_Posted by naoki[bot] • job %s • log %s_\n", jobID, jobLogID)
	return b.String()
}
