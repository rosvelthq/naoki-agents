package boot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/ensurepr"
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

	workspaces, runMode, err := u.resolveWorkspaces(ctx, row.ID, row.TicketID)
	if err != nil {
		u.markError(ctx, row, err)
		return Response{}, err
	}

	endpoints, bootErr := u.bootEnvironment(ctx, row.ID, workspaces, execlib.BranchName(row.TicketID), runMode)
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
func (u *UseCase) resolveWorkspaces(ctx context.Context, environmentID, ticketID string) ([]proclib.WorkspaceEnv, variable.RunMode, error) {
	tk, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, "", fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	tracker, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return nil, "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return nil, "", fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}

	links, err := u.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return nil, "", fmt.Errorf("list repo links: %w", err)
	}
	if len(links) == 0 {
		return nil, "", errors.New("project has no linked repositories")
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
		return nil, "", err
	}

	workspaces := make([]proclib.WorkspaceEnv, 0, len(links))
	for _, row := range links {
		ws, gate, err := u.resolveOne(ctx, environmentID, tracker.ProjectID, row.Link, row.Repository, ticketID, valueTarget)
		if err != nil {
			return nil, "", err
		}
		if gate != nil {
			return nil, "", errors.New(gate.Note)
		}
		workspaces = append(workspaces, ws)
	}
	return workspaces, runMode, nil
}

func (u *UseCase) resolveOne(ctx context.Context, environmentID, projectID string, link vcs.RepositoryLink, repo vcs.Repository, ticketID string, valueTarget variable.ValueTarget) (proclib.WorkspaceEnv, *proclib.GateFailure, error) {
	// zeroConfig relaxes the strict preflight gates for interactive development
	// boots so a plain repo — no evaluated OCI image, no (or broken) NAOKIFILE,
	// missing dev secrets — still boots into a live, agent-workable environment,
	// mirroring Cursor's cloud model. Production/pipeline targets keep every gate.
	zeroConfig := valueTarget == variable.ValueTargetDevelopment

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
		if !zeroConfig {
			return ws, gate, nil
		}
		// Dev: no evaluated OCI image → boot on the universal base image directly
		// (Build stays nil; BootConfig falls back to IMAGE.BASE).
		build = nil
	}
	ws.Build = build

	// Resolve + parse the repo's NAOKIFILE. In dev, any failure falls through to
	// a synthesized, domain-valid NAOKIFILE so the boot never chokes on a repo
	// that simply has not been adapted for Naoki yet.
	parsedOK := false
	if nfBytes, resolveErr := u.naokifileRes.Resolve(ctx, repo.ID); resolveErr != nil {
		if !zeroConfig {
			return ws, proclib.GateSetupFailed(repo.FullName, "resolve naokifile", resolveErr), nil
		}
	} else if parsed, parseErr := u.naokifilePars.Parse(ctx, nfBytes.Content); parseErr != nil {
		if !zeroConfig {
			return ws, proclib.GateSetupFailed(repo.FullName, "parse naokifile", parseErr), nil
		}
	} else {
		ws.Naoki = parsed.Naokifile
		parsedOK = true
	}
	if !parsedOK {
		hostPort := DevHostPortFor(environmentID, ws.ShortName)
		ws.Naoki = SynthesizeZeroConfigNaokifile(ws.ShortName, hostPort, 0)
	}

	envRes, err := u.envResolver.ResolveRuntime(ctx, resolveenv.ResolveRuntimeInput{
		ProjectID: projectID, RepositoryID: repo.ID, ValueTarget: valueTarget, TicketID: ticketID,
		ImageEnv: ws.Naoki.MergedImageEnvironment(),
		WorkflowsEnv: ws.Naoki.MergedWorkflowsEnvironment(),
	})
	if err != nil {
		return ws, nil, fmt.Errorf("resolve runtime env: %w", err)
	}
	if gate := proclib.GateAwaitingConfiguration(envRes, repo.FullName); gate != nil && !zeroConfig {
		// Dev boots don't block on missing secrets — the environment comes up and
		// the "need N keys" state is surfaced to the user instead of gating.
		return ws, gate, nil
	}
	ws.Env = envRes
	return ws, nil, nil
}

func (u *UseCase) bootEnvironment(ctx context.Context, environmentID string, workspaces []proclib.WorkspaceEnv, branchName string, runMode variable.RunMode) ([]domainenvironment.Endpoint, error) {
	if len(workspaces) == 0 {
		return nil, errors.New("no workspaces to boot")
	}
	if err := envshared.AssertUniqueContainerNames(workspaces); err != nil {
		return nil, err
	}
	if err := envshared.AssertHostPortBindingsUnique(workspaces); err != nil {
		return nil, err
	}
	if err := envshared.AssertEnvironmentPortsPublished(workspaces); err != nil {
		return nil, err
	}
	entry := envshared.EntryWorkspace(workspaces)
	entryKey := entry.ShortName
	entryPort, err := entry.Naoki.Image.PrimaryPort()
	if err != nil {
		return nil, fmt.Errorf("entry %s: %w", entryKey, err)
	}
	peerEnv, err := envshared.PeerServiceEnv(workspaces)
	if err != nil {
		return nil, err
	}
	healthPath := envshared.HealthCheckPath(entry, int(entryPort))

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
			key := ws.ShortName
			ref, ports, err := u.bootOneService(ctx, environmentID, group, ws, key, peerEnv, branchName, runMode)
			results[idx] = bootResult{key: key, containerRef: ref, ports: ports, err: err}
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
				EnvironmentID: environmentID,
				ContainerName: res.key,
				HostPort:      binding.HostPort,
				ContainerPort: binding.ContainerPort,
				ContainerRef:  res.containerRef,
			})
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
		if err := group.Release(ws.ShortName); err != nil {
			_ = group.Disconnect()
			return nil, fmt.Errorf("release environment container %s: %w", ws.ShortName, err)
		}
	}
	return endpoints, nil
}

func (u *UseCase) bootOneService(
	ctx context.Context,
	environmentID string,
	group output.EnvironmentsGroup,
	ws proclib.WorkspaceEnv,
	serviceKey string,
	peerEnv map[string]string,
	branchName string,
	runMode variable.RunMode,
) (string, []envshared.PublishedPort, error) {
	portSpecs, err := ws.Naoki.Image.ResolvedPorts()
	if err != nil {
		return "", nil, fmt.Errorf("ports: %w", err)
	}
	bootCfg, err := envshared.BootConfig(environmentID, ws, serviceKey, peerEnv)
	if err != nil {
		return "", nil, err
	}
	publishedHostPort, err := ws.Naoki.Image.PublishedHostPortForPrimary()
	if err != nil {
		return "", nil, fmt.Errorf("published host port: %w", err)
	}
	previewIn := envshared.PreviewRuntimeInput{
		EnvironmentID:     environmentID,
		HostPort:          int(publishedHostPort),
		EnvironmentDomain: u.cfg.EnvironmentDomain,
		PublicBaseURL:     u.cfg.PublicBaseURL,
	}
	envshared.ApplyPreviewRuntimeEnv(bootCfg.Env, previewIn)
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

	if err := envshared.ConfigureNextPreviewRuntime(ctx, wsEnv, wsPath, previewIn); err != nil {
		return "", nil, fmt.Errorf("configure next preview runtime: %w", err)
	}
	// Set skip-worktree before the build runs so the agent's commits never sweep
	// the env-specific preview patches (nor Next's tsconfig rewrite below) into
	// the branch.
	if err := envshared.IgnorePreviewManagedEdits(ctx, wsEnv, wsPath); err != nil {
		return "", nil, fmt.Errorf("ignore preview-managed edits: %w", err)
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
		if spec.HostPort == 0 {
			continue
		}
		ports = append(ports, envshared.PublishedPort{
			HostPort:      int(spec.HostPort),
			ContainerPort: int(spec.ContainerPort),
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
