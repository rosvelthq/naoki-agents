package boot

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ensurepr"
	envshared "naokiagents/service/core/application/library/environments"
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

	endpoints, bootErr := u.bootEnvironment(ctx, row.ID, workspaces, execlib.BranchName(row.TicketID), runMode, target)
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
		ImageEnv:     ws.Naoki.MergedImageEnvironment(),
		WorkflowsEnv: ws.Naoki.MergedWorkflowsEnvironment(),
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

func (u *UseCase) bootEnvironment(ctx context.Context, environmentID string, workspaces []proclib.WorkspaceEnv, branchName string, runMode variable.RunMode, target variable.ValueTarget) ([]domainenvironment.Endpoint, error) {
	if len(workspaces) == 0 {
		return nil, errors.New("no workspaces to boot")
	}
	if err := envshared.AssertUniqueContainerNames(workspaces); err != nil {
		return nil, err
	}
	bindings, err := envshared.AssignServiceBindings(workspaces)
	if err != nil {
		return nil, err
	}
	entry := envshared.EntryWorkspace(workspaces)
	entryKey := envshared.ServiceName(entry)
	entryPort, err := entry.Naoki.Image.PrimaryPort()
	if err != nil {
		return nil, fmt.Errorf("entry %s: %w", entryKey, err)
	}
	peerEnv, err := envshared.PeerServiceEnv(workspaces)
	if err != nil {
		return nil, err
	}
	// Group-scoped: slug → NKI__SERVICE__* names / net alias; RouteID → public URL values.
	nki := envshared.NewNkiResolver(
		u.cfg.EnvironmentDomain,
		u.cfg.PublicBaseURL,
		string(target),
		envshared.NkiEndpointsFromBindings(bindings),
	)
	healthPath := envshared.HealthCheckPath(entry, int(entryPort))

	group := u.envProvider.NewGroup()

	type bootResult struct {
		key          string
		routeID      string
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
			ref, ports, err := u.bootOneService(ctx, environmentID, group, ws, key, peerEnv, nki, b, branchName, runMode)
			results[idx] = bootResult{key: key, routeID: b.RouteID, containerRef: ref, ports: ports, err: err}
		}(i, ws)
	}
	wg.Wait()

	var firstErr error
	var entryReady bool
	endpoints := make([]domainenvironment.Endpoint, 0)
	for _, res := range results {
		if res.err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", res.key, res.err)
		}
		if res.containerRef == "" {
			continue
		}
		for _, binding := range res.ports {
			endpoints = append(endpoints, domainenvironment.Endpoint{
				ID:            res.routeID,
				EnvironmentID: environmentID,
				ContainerName: res.key,
				HostPort:      binding.HostPort,
				ContainerPort: binding.ContainerPort,
				ContainerRef:  res.containerRef,
			})
			// One primary endpoint row per service (first published port).
			break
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
			return nil, fmt.Errorf("release environment container %s: %w", key, err)
		}
	}
	return envshared.OrderEndpointsEntryLast(endpoints, entryKey), nil
}

func (u *UseCase) bootOneService(
	ctx context.Context,
	environmentID string,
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
	previewIn := envshared.PreviewRuntimeInput{
		RouteID:           binding.RouteID,
		EnvironmentDomain: u.cfg.EnvironmentDomain,
		PublicBaseURL:     u.cfg.PublicBaseURL,
	}
	envshared.ApplyPreviewRuntimeEnv(bootCfg.Env, previewIn)
	// Resolve nki references (sugar or canonical) in variables and inject the
	// group-scoped NKI__SERVICE__* / NKI__TARGET vars so the app reads its wiring
	// from env, not from Host.
	envshared.ApplyNkiEnv(bootCfg.Env, nki)
	wsEnv, err := group.Boot(ctx, serviceKey, bootCfg)
	if err != nil {
		return "", nil, fmt.Errorf("boot container: %w", err)
	}
	wsPath := envshared.EffectiveWorkspaceDir(wsEnv.Config())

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

	if setup, ok := ws.Naoki.Workflows.Scripts[naokifile.SetupScriptName]; ok {
		setupCtx, cancel := context.WithTimeout(ctx, ws.Naoki.MergedWorkflowsEnvironment().ResolvedTimeout())
		stepOut, setupErr := u.shellSteps.Execute(setupCtx, interfaces.WorkspaceShellStepsRequest{
			Environment: wsEnv, WorkingDir: wsPath, Script: setup,
			EnvValues: ws.Env.EnvValues, SecretValues: ws.Env.SecretValues,
		})
		cancel()
		if setupErr != nil {
			return "", nil, fmt.Errorf("setup: %w", setupErr)
		}
		if stepOut.ExitCode != 0 {
			return "", nil, fmt.Errorf("setup exit %d: %s", stepOut.ExitCode, strings.TrimSpace(stepOut.LastStderr))
		}
	}

	if runMode == variable.RunModeBuildStart {
		if build, ok := ws.Naoki.Workflows.Scripts[naokifile.BuildScriptName]; ok {
			buildCtx, cancel := context.WithTimeout(ctx, ws.Naoki.MergedWorkflowsEnvironment().ResolvedTimeout())
			stepOut, buildErr := u.shellSteps.Execute(buildCtx, interfaces.WorkspaceShellStepsRequest{
				Environment: wsEnv, WorkingDir: wsPath, Script: build,
				EnvValues: ws.Env.EnvValues, SecretValues: ws.Env.SecretValues,
			})
			cancel()
			if buildErr != nil {
				return "", nil, fmt.Errorf("build: %w", buildErr)
			}
			if stepOut.ExitCode != 0 {
				return "", nil, fmt.Errorf("build exit %d: %s", stepOut.ExitCode, strings.TrimSpace(stepOut.LastStderr))
			}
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
	supervisor := envshared.RunSupervisorScript(run)
	startCmd := envshared.SupervisorInstallCommand(supervisor)
	if res, err := wsEnv.Exec(ctx, []string{"/bin/sh", "-c", startCmd}, wsPath); err != nil {
		return "", nil, fmt.Errorf("start supervisor: %w", err)
	} else if res.ExitCode != 0 {
		return "", nil, fmt.Errorf("start supervisor exit %d: %s", res.ExitCode, res.Stderr)
	}

	ports := make([]envshared.PublishedPort, 0, len(portSpecs))
	for _, spec := range portSpecs {
		containerPort := int(spec.ContainerPort)
		if containerPort <= 0 {
			continue
		}
		hostPort := int(spec.HostPort)
		if hostPort <= 0 {
			addr, err := u.envProvider.ContainerReachableAddr(ctx, wsEnv.Name(), environmentID, containerPort)
			if err != nil {
				return "", nil, fmt.Errorf("resolve published port %d: %w", containerPort, err)
			}
			_, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return "", nil, fmt.Errorf("parse published addr %q: %w", addr, err)
			}
			hostPort, err = strconv.Atoi(portStr)
			if err != nil || hostPort <= 0 {
				return "", nil, fmt.Errorf("invalid published host port in %q", addr)
			}
		}
		ports = append(ports, envshared.PublishedPort{
			HostPort:      hostPort,
			ContainerPort: containerPort,
		})
	}
	return wsEnv.Name(), ports, nil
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
