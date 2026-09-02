package boot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"naokiagents/service/core/application/library/ensurepr"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/phases"
	"naokiagents/service/core/application/library/integrationrefs"
	resolveenv "naokiagents/service/core/application/services/projects"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.EnvironmentID == "" {
		return Response{}, errors.New("boot_environment: environment_id is required")
	}

	row, err := u.environments.GetByID(ctx, cmd.EnvironmentID)
	if err != nil {
		return Response{}, fmt.Errorf("get environment: %w", err)
	}
	if row == nil {
		return Response{}, fmt.Errorf("environment not found: %s", cmd.EnvironmentID)
	}
	if row.Status == domainenvironment.StatusRunning {
		existing, err := u.environments.ListEndpointsByEnvironmentID(ctx, cmd.EnvironmentID)
		if err != nil {
			return Response{}, fmt.Errorf("list endpoints: %w", err)
		}
		if len(existing) > 0 {
			return Response{EnvironmentID: row.ID, Status: string(row.Status)}, nil
		}
	}
	if row.Status != domainenvironment.StatusBooting {
		return Response{}, fmt.Errorf("environment %s is %s, expected BOOTING", row.ID, row.Status)
	}

	workspaces, runMode, target, err := u.resolveWorkspaces(ctx, row.TicketID)
	if err != nil {
		u.markError(ctx, row, err)
		return Response{}, err
	}

	endpoints, bootErr := u.bootEnvironment(ctx, row.ID, row.TicketID, workspaces, execlib.BranchName(row.TicketID), runMode, target)
	if bootErr != nil {
		u.markError(ctx, row, bootErr)
		return Response{}, bootErr
	}
	if err := u.environments.ReplaceEndpoints(ctx, row.ID, endpoints); err != nil {
		u.markError(ctx, row, err)
		return Response{}, fmt.Errorf("persist endpoints: %w", err)
	}

	row.Status = domainenvironment.StatusRunning
	row.LastError = ""
	if err := u.environments.Update(ctx, *row); err != nil {
		return Response{}, fmt.Errorf("mark running: %w", err)
	}
	envshared.PublishEnvironmentChanged(ctx, u.broadcast, row.TicketID, row.ID, string(row.Status), "")
	return Response{EnvironmentID: row.ID, Status: string(row.Status)}, nil
}

func (u *UseCase) markError(ctx context.Context, row *domainenvironment.Environment, err error) {
	row.Status = domainenvironment.StatusError
	row.LastError = err.Error()
	_ = u.environments.Update(ctx, *row)
	envshared.PublishEnvironmentChanged(ctx, u.broadcast, row.TicketID, row.ID, string(row.Status), row.LastError)
}

// resolveWorkspaces mirrors resources/environments/create.resolveWorkspaces — keep both in sync.
// A shared home is blocked until the legacy services/projects and services/workspace
// contracts move to interfaces.*; see
// docs/source/service/flows/orchestrator/environment-workspace-resolution.md.
func (u *UseCase) resolveWorkspaces(ctx context.Context, ticketID string) ([]proclib.WorkspaceEnv, variable.RunMode, variable.ValueTarget, error) {
	tk, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, "", "", fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, "", "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	tracker, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return nil, "", "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return nil, "", "", fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}

	links, err := u.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return nil, "", "", fmt.Errorf("list repo links: %w", err)
	}
	if len(links) == 0 {
		return nil, "", "", errors.New("project has no linked repositories")
	}

	valueTarget := variable.ValueTarget(tk.ActiveValueTarget)
	if valueTarget == "" {
		valueTarget = variable.ValueTargetDevelopment
	}
	runMode := variable.RunMode(tk.ActiveRunMode)
	if runMode == "" {
		runMode = variable.RunModeRun
	}
	if _, err := variable.ParseRunMode(string(runMode)); err != nil {
		return nil, "", "", err
	}

	workspaces := make([]proclib.WorkspaceEnv, 0, len(links))
	for _, row := range links {
		ws, gate, err := u.resolveOne(ctx, tracker.ProjectID, row.Link, row.Repository, ticketID, valueTarget)
		if err != nil {
			return nil, "", "", err
		}
		if gate != nil {
			return nil, "", "", errors.New(gate.Note)
		}
		workspaces = append(workspaces, ws)
	}
	return workspaces, runMode, valueTarget, nil
}

func (u *UseCase) resolveOne(ctx context.Context, projectID string, link vcs.RepositoryLink, repo vcs.Repository, ticketID string, valueTarget variable.ValueTarget) (proclib.WorkspaceEnv, *proclib.GateFailure, error) {
	owner, name, err := execlib.SplitFullName(repo.FullName)
	if err != nil {
		return proclib.WorkspaceEnv{}, nil, fmt.Errorf("link %s: %w", link.ID, err)
	}
	ws := proclib.WorkspaceEnv{
		Repo: repo, Owner: owner, Name: name, ShortName: name,
		Branch: proclib.LinkDefaultBranch(link.DefaultBranch),
	}
	inst, err := u.installations.GetByID(ctx, repo.InstallationID)
	if err != nil {
		return ws, nil, fmt.Errorf("get installation: %w", err)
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
		return ws, nil, fmt.Errorf("repo image lookup: %w", err)
	}
	if gate := proclib.GateMissingRepoImage(build, repo.FullName); gate != nil {
		return ws, gate, nil
	}
	ws.Build = build

	nfBytes, err := u.naokifileRes.Resolve(ctx, repo.ID)
	if err != nil {
		return ws, proclib.GateSetupFailed(repo.FullName, "resolve naokifile", err), nil
	}
	parsed, err := u.naokifilePars.Parse(ctx, nfBytes.Content)
	if err != nil {
		return ws, proclib.GateSetupFailed(repo.FullName, "parse naokifile", err), nil
	}
	ws.Naoki = parsed.Naokifile

	envRes, err := u.envResolver.ResolveRuntime(ctx, resolveenv.ResolveRuntimeInput{
		ProjectID: projectID, RepositoryID: repo.ID, ValueTarget: valueTarget, TicketID: ticketID,
		ImageEnv:             ws.Naoki.MergedImageEnvironment(),
		WorkflowsEnv:         ws.Naoki.MergedWorkflowsEnvironment(),
		IntegrationTemplates: integrationrefs.RuntimeTemplates(ws.Naoki),
	})
	if err != nil {
		return ws, nil, fmt.Errorf("resolve runtime env: %w", err)
	}
	if gate := proclib.GateAwaitingConfiguration(envRes, repo.FullName); gate != nil {
		return ws, gate, nil
	}
	ws.Env = envRes
	return ws, nil, nil
}

func (u *UseCase) bootEnvironment(ctx context.Context, environmentID, ticketID string, workspaces []proclib.WorkspaceEnv, branchName string, runMode variable.RunMode, target variable.ValueTarget) ([]domainenvironment.Endpoint, error) {
	resolved, err := phases.Resolve(workspaces, phases.ResolveOptions{
		EnvironmentDomain: u.cfg.EnvironmentDomain,
		PublicBaseURL:     u.cfg.PublicBaseURL,
		Target:            string(target),
	})
	if err != nil {
		return nil, err
	}
	bindings := resolved.Bindings
	peerEnv := resolved.Peers
	nki := resolved.NKI
	entryKey := resolved.Entry.Key
	entryPort := resolved.Entry.Port
	healthPath := resolved.Entry.HealthPath

	group := u.envProvider.NewGroup()

	type bootResult struct {
		key          string
		containerRef string
		ports        []envshared.PublishedPort
		err          error
	}
	results := make([]bootResult, len(workspaces))
	var wg sync.WaitGroup
	for i, ws := range workspaces {
		wg.Add(1)
		go func(idx int, ws proclib.WorkspaceEnv) {
			defer wg.Done()
			key := envshared.ServiceName(ws)
			b := bindings[key]
			ref, ports, err := u.bootOneService(ctx, environmentID, ticketID, group, ws, key, peerEnv, nki, b, branchName, runMode)
			results[idx] = bootResult{key: key, containerRef: ref, ports: ports, err: err}
		}(i, ws)
	}
	wg.Wait()

	var firstErr error
	var entryReady bool
	endpoints := make([]domainenvironment.Endpoint, 0)
	for i, res := range results {
		if res.err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", res.key, res.err)
		}
		if res.containerRef == "" {
			continue
		}
		ws := workspaces[i]
		slugs, err := envshared.DeclaredNkiServiceSlugs(ws)
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", res.key, err)
			continue
		}
		for _, slug := range slugs {
			b := bindings[slug]
			if b.RouteID == "" {
				continue
			}
			for _, pub := range res.ports {
				if pub.ContainerPort != b.ListenPort {
					continue
				}
				endpoints = append(endpoints, domainenvironment.Endpoint{
					ID:            b.RouteID,
					EnvironmentID: environmentID,
					// Face slug (not Boot key): multi-face shares one container/host
					// port; distinct names are required to persist each public route.
					ContainerName: slug,
					HostPort:      pub.HostPort,
					ContainerPort: pub.ContainerPort,
					ContainerRef:  res.containerRef,
				})
				break
			}
		}
		if res.key == entryKey {
			entryReady = true
		}
	}
	if firstErr != nil {
		_ = group.Disconnect()
		return nil, firstErr
	}
	if !entryReady {
		_ = group.Disconnect()
		return nil, fmt.Errorf("entry service %q did not boot", entryKey)
	}

	entryEnv, err := group.Get(entryKey)
	if err != nil {
		_ = group.Disconnect()
		return nil, err
	}
	if err := envshared.WaitEnvironmentReady(ctx, entryEnv, int(entryPort), healthPath, u.cfg.ReadinessTimeout); err != nil {
		_ = group.Disconnect()
		return nil, err
	}

	for _, ws := range workspaces {
		key := envshared.ServiceName(ws)
		if err := group.Release(key); err != nil {
			_ = group.Disconnect()
			return nil, fmt.Errorf("release environment %s: %w", key, err)
		}
	}
	return envshared.OrderEndpointsEntryLast(endpoints, entryKey), nil
}

func (u *UseCase) bootOneService(
	ctx context.Context,
	environmentID string,
	ticketID string,
	group output.EnvironmentsGroup,
	ws proclib.WorkspaceEnv,
	serviceKey string,
	peerEnv map[string]string,
	nki *envshared.NkiResolver,
	binding envshared.ServiceBinding,
	branchName string,
	runMode variable.RunMode,
) (string, []envshared.PublishedPort, error) {
	portSpecs := binding.PortSpec
	if len(portSpecs) == 0 {
		return "", nil, fmt.Errorf("ports: no assigned host ports for %s", serviceKey)
	}
	bootCfg, err := envshared.BootConfig(environmentID, ws, serviceKey, peerEnv, portSpecs)
	if err != nil {
		return "", nil, err
	}
	if aliases, err := envshared.DeclaredNkiServiceSlugs(ws); err == nil {
		bootCfg.NetworkAliases = aliases
	} else {
		return "", nil, err
	}
	previewIn := envshared.PreviewRuntimeInput{
		RouteID:           binding.RouteID,
		EnvironmentDomain: u.cfg.EnvironmentDomain,
		PublicBaseURL:     u.cfg.PublicBaseURL,
	}
	envshared.ApplyPreviewRuntimeEnv(bootCfg.Env, previewIn)
	// Ticket identity for the workload (external resource naming / git compare).
	// Overlays win; nkfile/local paths never call this with a ticket id.
	meta := envshared.MetaEnvInput{
		TicketID:   ticketID,
		BranchBase: ws.Branch,
		BranchHead: branchName,
	}
	envshared.ApplyMetaEnv(bootCfg.Env, meta)

	booted, err := phases.BootService(ctx, group, serviceKey, bootCfg, nki)
	if err != nil {
		return "", nil, err
	}
	wsEnv, wsPath := booted.Env, booted.WorkingDir

	// Platform-only from here to the SETUP call: the workspace is ephemeral storage
	// that gets cleared and populated from VCS. The nkfile devtool bind-mounts the
	// developer's real working tree and must never reach this code.
	repoKey := ws.Owner + "/" + ws.Name
	if res, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf("rm -rf %s/* %s/.[!.]* %s/..?* 2>/dev/null || true", wsPath, wsPath, wsPath)},
		"/",
	); err != nil {
		return "", nil, fmt.Errorf("clear workspace: %w", err)
	} else if res.ExitCode != 0 {
		return "", nil, fmt.Errorf("clear workspace exit %d", res.ExitCode)
	}

	cloneURL, err := ws.Provider.InstallationCloneURL(ctx, ws.Owner, ws.Name)
	if err != nil {
		return "", nil, fmt.Errorf("clone url: %w", err)
	}
	if err := execlib.BootstrapWorkspace(ctx, wsEnv, repoKey, ws.Branch, cloneURL, branchName, wsPath); err != nil {
		return "", nil, err
	}
	if err := execlib.MaterializeRemoteBranch(ctx, wsEnv, repoKey, branchName, wsPath); err != nil {
		return "", nil, err
	}
	if err := u.ensureExecutionPR(ctx, environmentID, ws, branchName); err != nil {
		return "", nil, err
	}

	values := phases.ScriptValues{
		EnvValues:    envshared.EnvValuesWithMeta(ws.Env.EnvValues, meta),
		SecretValues: ws.Env.SecretValues,
	}
	if err := u.runBootScript(ctx, booted, ws, naokifile.SetupScriptName, values); err != nil {
		return "", nil, err
	}
	if runMode == variable.RunModeBuildStart {
		if err := u.runBootScript(ctx, booted, ws, naokifile.BuildScriptName, values); err != nil {
			return "", nil, err
		}
	}

	run, ok := ws.Naoki.Workflows.Scripts[naokifile.RunScriptName]
	if runMode == variable.RunModeBuildStart {
		if start, hasStart := ws.Naoki.Workflows.Scripts[naokifile.StartScriptName]; hasStart {
			run, ok = start, true
		}
	}
	if !ok {
		if runMode == variable.RunModeBuildStart {
			return "", nil, errors.New("naokifile missing WORKFLOWS.SCRIPTS.START (and RUN fallback)")
		}
		return "", nil, errors.New("naokifile missing WORKFLOWS.SCRIPTS.RUN")
	}
	if err := phases.StartSupervisor(ctx, booted, run); err != nil {
		return "", nil, err
	}

	ports, err := phases.PublishedPorts(ctx, u.envProvider, booted, environmentID, portSpecs)
	if err != nil {
		return "", nil, err
	}
	return wsEnv.Name(), ports, nil
}

// runBootScript runs an optional boot-time script (SETUP, BUILD). A NAOKIFILE that
// declares no such script is not an error here — the platform boots repos that have
// nothing to build. A non-zero exit is.
func (u *UseCase) runBootScript(ctx context.Context, booted phases.Booted, ws proclib.WorkspaceEnv, name string, values phases.ScriptValues) error {
	exitCode, lastStderr, err := phases.RunNamedScript(ctx, u.shellSteps, booted, ws.Naoki, name, values)
	if err != nil {
		var notFound phases.ErrScriptNotFound
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	if exitCode != 0 {
		return fmt.Errorf("%s exit %d: %s", strings.ToLower(name), exitCode, strings.TrimSpace(lastStderr))
	}
	return nil
}

func (u *UseCase) ensureExecutionPR(ctx context.Context, environmentID string, ws proclib.WorkspaceEnv, branchName string) error {
	if ws.Provider == nil {
		return fmt.Errorf("ensure PR: vcs provider missing for %s/%s", ws.Owner, ws.Name)
	}
	base := strings.TrimSpace(ws.Branch)
	if base == "" {
		base = "main"
	}
	title := fmt.Sprintf("[naoki] %s", branchName)
	if row, err := u.environments.GetByID(ctx, environmentID); err == nil && row != nil {
		if tk, err := u.tickets.GetByID(ctx, row.TicketID); err == nil && tk != nil {
			if name := strings.TrimSpace(tk.Name); name != "" {
				title = fmt.Sprintf("[naoki] %s", name)
			}
		}
	}
	_, err := ensurepr.Ensure(ctx, ws.Provider, ensurepr.Input{
		Owner:      ws.Owner,
		Repo:       ws.Name,
		HeadBranch: branchName,
		BaseBranch: base,
		Title:      title,
		Body:       "Naoki execution branch for this ticket. Work in progress — the platform updates this PR as work lands.",
	})
	if err != nil {
		return fmt.Errorf("ensure PR for %s/%s: %w", ws.Owner, ws.Name, err)
	}
	return nil
}
