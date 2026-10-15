package sessionagent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	"naokiagents/service/core/application/library/sessionworkspace"
	"naokiagents/service/core/application/library/supabasepreview"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/definition"
	fsapplypatch "naokiagents/service/core/application/library/tools/namespaces/fs/applypatch"
	fseditfile "naokiagents/service/core/application/library/tools/namespaces/fs/editfile"
	fsfindfiles "naokiagents/service/core/application/library/tools/namespaces/fs/findfiles"
	fsgrep "naokiagents/service/core/application/library/tools/namespaces/fs/grep"
	fslistdir "naokiagents/service/core/application/library/tools/namespaces/fs/listdir"
	fsreadfile "naokiagents/service/core/application/library/tools/namespaces/fs/readfile"
	fswritefile "naokiagents/service/core/application/library/tools/namespaces/fs/writefile"
	gitcommit "naokiagents/service/core/application/library/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/service/core/application/library/tools/namespaces/git/gitdiff"
	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	gitlog "naokiagents/service/core/application/library/tools/namespaces/git/gitlog"
	gitstatus "naokiagents/service/core/application/library/tools/namespaces/git/gitstatus"
	"naokiagents/service/core/application/library/tools/namespaces/mcp"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	shellprocesslist "naokiagents/service/core/application/library/tools/namespaces/shell/processlist"
	shellprocesslogs "naokiagents/service/core/application/library/tools/namespaces/shell/processlogs"
	shellprocessstart "naokiagents/service/core/application/library/tools/namespaces/shell/processstart"
	shellprocessstop "naokiagents/service/core/application/library/tools/namespaces/shell/processstop"
	shellrun "naokiagents/service/core/application/library/tools/namespaces/shell/run"
	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	"naokiagents/service/core/application/library/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (s *service) tools(ctx context.Context, req toolsRequest) ([]agentloopsvc.Tool, error) {
	if req.Ticket == nil {
		return nil, fmt.Errorf("sessionagent: ticket is required")
	}
	// Resolved once: it costs a tracker lookup and both the ticket scope and the
	// MCP meta-tools need the same answer.
	projectID := s.projectID(ctx, req)
	var tools []agentloopsvc.Tool
	if s.writes != nil && req.AccountID != "" {
		// A session owns a ticket in a project, so it authors inside that scope:
		// its own ticket, follow-up tickets, and the agents/skills its work runs
		// on. The scope is what keeps it out of the rest of the organization.
		tools = append(tools, s.writes.SessionTools(req.AccountID, interfaces.SessionToolScope{
			TicketID:  req.Ticket.ID,
			ProjectID: projectID,
		})...)
		// The MCP catalog is organization-wide, so it is not scoped like the
		// ticket tools: a session wires the same servers chat does, and then
		// reaches them through the meta-tools below.
		tools = append(tools, s.writes.MCPTools(req.AccountID)...)
	}
	// The session's title and summary are not the agent's job: the state
	// keeper folds every turn into them after it ends (see keepState).
	tools = append(tools,
		&enableWorkspaceTool{svc: s, ticket: req.Ticket, accountID: req.AccountID, projectID: req.ProjectID, orgID: req.OrgID, events: req.Events},
	)
	if s.appRetrier != nil {
		tools = append(tools, &restartAppTool{svc: s, ticket: req.Ticket})
	}
	// Reading the web is not workspace work: a session scoping a change needs
	// docs before it has a checkout, so these register regardless of boot state.
	if s.webSearch != nil {
		tools = append(tools, websearch.New(s.webSearch))
	}
	if s.webFetch != nil {
		tools = append(tools, webfetch.New(s.webFetch))
	}
	if s.mcpProvider != nil && s.mcpServers != nil {
		tools = append(tools, mcp.Tools(s.mcpProvider, s.mcpServers, req.OrgID, projectID)...)
	}
	tools = append(tools, s.memoryTools(ctx, req, projectID)...)

	// Live host: workspace tools stay registered when the provider is wired so
	// the same turn can use write_file after naoki_enable_workspace returns
	// (Group re-reads RUNNING mid-turn). Missing-workspace tool hints must not
	// force a boot while the user is still planning — see core.workspaceMissingHint.
	if s.envs != nil && s.ecosystems != nil {
		host := agentlooptools.NewHost(s.ecosystems, sessionworkspace.NewGroup(req.Ticket.ID, s.envs))
		tools = append(tools, sessionWorkspaceToolset(host)...)
		// A session can edit the repository, so it can break the NAOKIFILE — and
		// it can be asked to change the runtime, which lives nowhere else. It
		// gets the same NAOKIFILE surface as an execution job.
		tools = append(tools, nfworkspace.Tools(host, nfworkspace.Deps{
			Parser: s.naokifilePars,
			Build:  s.naokifileBuild,
		})...)
		// done ends the principal loop; judged persist runs after RunTurn via
		// sub-agent fan-out (one loop per workspace) — not a done gate.
		tools = append(tools, donetool.New())
	}
	return tools, nil
}

func sessionWorkspaceToolset(host *agentlooptools.Host) []agentloopsvc.Tool {
	return []agentloopsvc.Tool{
		fsreadfile.New(host),
		fseditfile.New(host),
		fswritefile.New(host),
		fsapplypatch.New(host),
		fslistdir.New(host),
		fsfindfiles.New(host),
		fsgrep.New(host),
		shellrun.New(host),
		shellprocessstart.New(host),
		shellprocesslist.New(host),
		shellprocesslogs.New(host),
		shellprocessstop.New(host),
		gitstatus.New(host),
		gitdiff.New(host),
		gitlog.New(host),
		gitcommit.New(host),
		gitensuretool.New(host),
	}
}

// projectID resolves the session's project, falling back to the ticket's
// tracker when the caller did not carry one. An empty result closes the
// project-scoped ticket tools rather than opening them onto the whole org.
func (s *service) projectID(ctx context.Context, req toolsRequest) string {
	if req.ProjectID != "" {
		return req.ProjectID
	}
	if s.trackers == nil || req.Ticket == nil {
		return ""
	}
	tracker, err := s.trackers.GetByID(ctx, req.Ticket.TicketTrackerID)
	if err != nil || tracker == nil {
		return ""
	}
	return tracker.ProjectID
}

// memoryTools are the person's naoki_remember_preference and, inside a
// project, the session's memory tools over the org + the project's linked
// repositories. Without memory wired, or without a project, there are none.
func (s *service) memoryTools(ctx context.Context, req toolsRequest, projectID string) []agentloopsvc.Tool {
	var tools []agentloopsvc.Tool
	if s.userMemory != nil && req.AccountID != "" {
		tools = append(tools, s.userMemory.Tools(req.AccountID)...)
	}
	if s.sessionMemory == nil || req.OrgID == "" || projectID == "" {
		return tools
	}
	links, err := s.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil {
		// Without the repository list the scope would silently shrink to
		// org-wide notes; better no memory tools than misleading ones.
		return tools
	}
	scope := interfaces.SessionMemoryScope{OrganizationID: req.OrgID, ProjectID: projectID}
	for _, link := range links {
		scope.Repositories = append(scope.Repositories, interfaces.SessionMemoryRepository{
			ID:   link.Repository.ID,
			Name: link.Repository.FullName,
		})
	}
	return append(tools, s.sessionMemory.Tools(scope, req.AccountID, req.ThreadID, req.TurnID, req.MemoryUse)...)
}

type toolsRequest struct {
	AccountID string
	Ticket    *ticket.Ticket
	ProjectID string
	OrgID     string
	Events    interfaces.SessionAgentTurnEvents
	ThreadID  string
	TurnID    string
	MemoryUse interfaces.MemoryUseCollector
}

type enableWorkspaceTool struct {
	svc       *service
	ticket    *ticket.Ticket
	accountID string
	projectID string
	orgID     string
	events    interfaces.SessionAgentTurnEvents
}

func (t *enableWorkspaceTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: "naoki_enable_workspace",
		Description: "Provision a workspace for this chat-as-ticket thread and BLOCK until it is RUNNING (or fails). " +
			"Call it only when the work needs code or a running app — while the user is planning, designing or scoping, stay in the conversation instead; booting costs minutes. " +
			"Infrastructure failure returns ok=false. An app failure still returns ok=true because the workspace remains usable. " +
			"After success, use write_file/read_file/shell_run with the workspace name from the result.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *enableWorkspaceTool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	if t.svc.lifecycle == nil || t.svc.envs == nil {
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail(
			"environments_not_configured",
			"environments not configured on this server",
			true,
			"",
		)}, nil
	}
	active, err := t.svc.envs.GetActiveByTicketID(ctx, t.ticket.ID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if active != nil {
		switch active.Status {
		case domainenvironment.StatusRunning:
			names := t.svc.workspaceNames(ctx, t.ticket.ID)
			return agentloopsvc.ToolOutput{Content: t.svc.formatEnvironmentReady(ctx, active, names, "")}, nil
		case domainenvironment.StatusBooting, domainenvironment.StatusPending, domainenvironment.StatusRebooting:
			ready, waitErr := t.svc.waitEnvironmentReady(ctx, t.ticket.ID, active.ID, t.events)
			if waitErr != nil {
				return agentloopsvc.ToolOutput{Content: t.svc.enableWorkspaceWaitFail(ctx, active.ID, waitErr)}, nil
			}
			names := t.svc.workspaceNames(ctx, t.ticket.ID)
			return agentloopsvc.ToolOutput{Content: t.svc.formatEnvironmentReady(ctx, ready, names, "")}, nil
		default:
			return agentloopsvc.ToolOutput{Content: enableWorkspaceFail(
				"environment_not_ready",
				fmt.Sprintf("environment exists but is %s", active.Status),
				true,
				active.ID,
			)}, nil
		}
	}

	tracker, err := t.svc.trackers.GetByID(ctx, t.ticket.TicketTrackerID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if tracker == nil {
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail("tracker_not_found", "tracker not found", true, "")}, nil
	}
	projectID := t.projectID
	if projectID == "" {
		projectID = tracker.ProjectID
	}
	links, err := t.svc.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if len(links) == 0 {
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail(
			"no_linked_repositories",
			"project has no linked repositories",
			true,
			"",
		)}, nil
	}
	link := links[0]
	repoID := link.Link.RepositoryID
	branch := link.Link.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	orgID := t.orgID
	if orgID == "" {
		orgID = t.ticket.OrganizationID
	}
	if err := t.svc.waitSupabasePreview(ctx, orgID, projectID, t.ticket.ID); err != nil {
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail(
			"supabase_preview_not_ready",
			err.Error(),
			true,
			"",
		)}, nil
	}
	ttl, err := t.svc.previewTTL(ctx, orgID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	row, err := t.svc.lifecycle.Provision(ctx, interfaces.EnvironmentProvisionRequest{
		OrganizationID: orgID,
		ProjectID:      projectID,
		TicketID:       t.ticket.ID,
		RepositoryID:   repoID,
		Branch:         branch,
		CreatedBy:      t.accountID,
		TTL:            ttl,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail(
			"provision_failed",
			err.Error(),
			true,
			"",
		)}, nil
	}
	ready, waitErr := t.svc.waitEnvironmentReady(ctx, t.ticket.ID, row.ID, t.events)
	if waitErr != nil {
		return agentloopsvc.ToolOutput{Content: t.svc.enableWorkspaceWaitFail(ctx, row.ID, waitErr)}, nil
	}
	names := t.svc.workspaceNames(ctx, t.ticket.ID)
	repoHint := link.Repository.FullName
	extra := fmt.Sprintf("repo=%s branch=%s", repoHint, branch)
	return agentloopsvc.ToolOutput{Content: t.svc.formatEnvironmentReady(ctx, ready, names, extra)}, nil
}

type restartAppTool struct {
	svc    *service
	ticket *ticket.Ticket
}

func (t *restartAppTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        "naoki_restart_app",
		Description: "Retry SETUP, BUILD, RUN, and readiness inside the existing workspace VM after fixing application code.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject, Properties: map[string]*definition.ToolSchema{}, AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *restartAppTool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	row, err := t.svc.envs.GetActiveByTicketID(ctx, t.ticket.ID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if row == nil || row.Status != domainenvironment.StatusRunning {
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail("environment_not_running", "no running workspace to retry", true, "")}, nil
	}
	if err := t.svc.appRetrier.RetryApp(ctx, row.ID); err != nil {
		updated, _ := t.svc.envs.GetByID(ctx, row.ID)
		if updated != nil && updated.AppError != "" {
			return agentloopsvc.ToolOutput{Content: enableWorkspaceFail("app_retry_failed", updated.AppError, false, row.ID)}, nil
		}
		return agentloopsvc.ToolOutput{Content: enableWorkspaceFail("app_retry_failed", err.Error(), false, row.ID)}, nil
	}
	updated, err := t.svc.envs.GetByID(ctx, row.ID)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	if updated == nil {
		updated = row
	}
	return agentloopsvc.ToolOutput{Content: t.svc.formatEnvironmentReady(ctx, updated, t.svc.workspaceNames(ctx, t.ticket.ID), "")}, nil
}

func (t *restartAppTool) ToHumanString(output.LLMToolCall) string { return "naoki_restart_app" }

func (s *service) previewTTL(ctx context.Context, organizationID string) (time.Duration, error) {
	if s.runtimeSettings == nil {
		return s.envTTL, nil
	}
	settings, err := s.runtimeSettings.Get(ctx, organizationID)
	if err != nil {
		return 0, fmt.Errorf("get organization runtime settings: %w", err)
	}
	return settings.PreviewTTL(s.envTTL), nil
}

func (t *enableWorkspaceTool) ToHumanString(_ output.LLMToolCall) string {
	return "naoki_enable_workspace"
}

func (s *service) waitSupabasePreview(ctx context.Context, organizationID, projectID, ticketID string) error {
	if s.supabase == nil || s.jobs == nil {
		return nil
	}
	deadline := time.Now().Add(s.bootWait)
	for {
		assignments, err := s.supabase.EnsureTicketAssignments(ctx, organizationID, projectID, ticketID)
		if err != nil {
			return err
		}
		ready, pendingIDs, err := supabasepreview.Evaluate(assignments)
		if err != nil {
			return err
		}
		if ready {
			return nil
		}
		requests := make([]interfaces.JobEnqueueRequest, 0, len(pendingIDs))
		for _, assignmentID := range pendingIDs {
			requests = append(requests, supabasebranchprovision.JobRequest{
				JobConfiguration: jobenqueue.JobConfiguration{OrgID: organizationID},
				AssignmentID:     assignmentID,
			})
		}
		if len(requests) > 0 {
			if _, err := s.jobs.Enqueue(ctx, requests...); err != nil {
				return err
			}
		}
		if !deadline.After(time.Now()) {
			return fmt.Errorf("timed out waiting for Supabase preview branches")
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *service) waitEnvironmentReady(
	ctx context.Context,
	ticketID, environmentID string,
	events interfaces.SessionAgentTurnEvents,
) (*domainenvironment.Environment, error) {
	deadline := time.Now().Add(s.bootWait)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	announced := false
	for {
		row, err := s.envs.GetByID(ctx, environmentID)
		if err != nil {
			return nil, err
		}
		if row == nil {
			active, err := s.envs.GetActiveByTicketID(ctx, ticketID)
			if err != nil {
				return nil, err
			}
			row = active
		}
		if row == nil {
			return nil, fmt.Errorf("environment disappeared while waiting")
		}
		switch row.Status {
		case domainenvironment.StatusRunning:
			if events.OnEnvironmentReady != nil {
				eps := s.endpointMaps(ctx, row.ID)
				events.OnEnvironmentReady(ctx, row.ID, eps)
			}
			return row, nil
		case domainenvironment.StatusError, domainenvironment.StatusStopped:
			msg := row.LastError
			if msg == "" {
				msg = string(row.Status)
			}
			if events.OnEnvironmentFailed != nil {
				events.OnEnvironmentFailed(ctx, "environment_"+strings.ToLower(string(row.Status)), msg)
			}
			return nil, fmt.Errorf("environment %s: %s", row.Status, msg)
		}
		if !announced && events.OnEnvironmentBooting != nil {
			events.OnEnvironmentBooting(ctx, row.ID, ticketID, "Preparing workspace…")
			announced = true
		}
		if time.Now().After(deadline) {
			if events.OnEnvironmentFailed != nil {
				events.OnEnvironmentFailed(ctx, "environment_timeout", "timed out waiting for environment")
			}
			return nil, fmt.Errorf("timed out waiting for environment %s (last status=%s)", environmentID, row.Status)
		}
		if events.OnKeepalive != nil {
			events.OnKeepalive(ctx)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *service) workspaceNames(ctx context.Context, ticketID string) []string {
	if s.envs == nil || s.ecosystems == nil {
		return nil
	}
	return agentlooptools.NewHost(s.ecosystems, sessionworkspace.NewGroup(ticketID, s.envs)).WorkspaceNames()
}

func enableWorkspaceFail(code, lastError string, doNotRetry bool, environmentID string) string {
	msg := strings.TrimSpace(lastError)
	if msg == "" {
		msg = code
	}
	hint := "Tell the user the real error. Do NOT call naoki_enable_workspace again in this turn."
	if code == "app_retry_failed" {
		// The app's own error mentions its port ("exited before listening on port 5173");
		// it is not a host port conflict, and the agent can fix it itself.
		hint = "The workspace is up; only the app failed to start. Read last_error, fix the code with the workspace tools, then call naoki_restart_app again."
	} else if strings.Contains(strings.ToLower(msg), "port") || strings.Contains(strings.ToLower(msg), "address already in use") || strings.Contains(msg, "10001") {
		hint = "Host port conflict (often another environment still bound). Ask the user to stop/destroy the other environment or free the port, then retry once after they confirm. Do NOT spam enable_workspace."
	}
	payload := map[string]any{
		"ok":           false,
		"code":         code,
		"last_error":   msg,
		"do_not_retry": doNotRetry,
		"hint":         hint,
	}
	if environmentID != "" {
		payload["environment_id"] = environmentID
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"code":%q,"last_error":%q,"do_not_retry":true}`, code, msg)
	}
	return string(b)
}

func (s *service) enableWorkspaceWaitFail(ctx context.Context, environmentID string, waitErr error) string {
	msg := waitErr.Error()
	if environmentID != "" && s.envs != nil {
		if row, err := s.envs.GetByID(ctx, environmentID); err == nil && row != nil {
			if strings.TrimSpace(row.LastError) != "" {
				msg = row.LastError
			}
			return enableWorkspaceFail("environment_"+strings.ToLower(string(row.Status)), msg, true, row.ID)
		}
	}
	return enableWorkspaceFail("environment_wait_failed", msg, true, environmentID)
}

func (s *service) formatEnvironmentReady(ctx context.Context, row *domainenvironment.Environment, names []string, extra string) string {
	note := "workspace and app are ready; use write_file/read_file/shell_run with workspace=<name>."
	if row.AppStatus == domainenvironment.AppStatusError {
		note = fmt.Sprintf("workspace is ready; the app failed to start: %s. Fix the code, then call naoki_restart_app (or the existing reboot tool) to retry.", row.AppError)
	} else if row.AppStatus != domainenvironment.AppStatusReady {
		note = "workspace is ready; the app is still starting. You can use the workspace tools now."
	}
	payload := map[string]any{
		"ok": true, "environment_id": row.ID, "workspaces": names,
		"app_status": string(row.AppStatus), "note": note,
	}
	if extra != "" {
		payload["detail"] = extra
	}
	views := s.endpointViews(ctx, row.ID)
	if len(views) > 0 {
		payload["endpoints"] = views
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf(`{"ok":true,"environment_id":%q,"note":%q}`, row.ID, note)
	}
	return string(b)
}

func (s *service) endpointViews(ctx context.Context, environmentID string) []envshared.EndpointView {
	if s.envs == nil || environmentID == "" {
		return nil
	}
	eps, err := s.envs.ListEndpointsByEnvironmentID(ctx, environmentID)
	if err != nil {
		return nil
	}
	return envshared.BuildEndpointViews(environmentID, eps, s.environmentDomain, s.publicBaseURL)
}

func (s *service) endpointMaps(ctx context.Context, environmentID string) []map[string]any {
	views := s.endpointViews(ctx, environmentID)
	out := make([]map[string]any, 0, len(views))
	for _, v := range views {
		out = append(out, map[string]any{
			"container_name": v.ContainerName,
			"host_port":      v.Port,
			"container_port": v.ContainerPort,
			"url":            v.URL,
			"is_entry":       v.IsEntry,
		})
	}
	return out
}
