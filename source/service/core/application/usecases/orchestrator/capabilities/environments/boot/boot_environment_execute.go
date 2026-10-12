package boot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/library/ensurepr"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/phases"
	"naokiagents/service/core/application/library/integrationrefs"
	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/unit"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/services/ecosystem"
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

	envshared.ReportBootPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhasePreparing)

	workspaces, runMode, target, err := u.resolveWorkspaces(ctx, row.TicketID)
	if err != nil {
		u.markError(ctx, row, err)
		return Response{}, err
	}
	// Admission runs here because every boot path (API, evaluation, execution,
	// git sync, the session agent) ends in this use case with resolved limits.
	cpuMillis, memoryMiB := resourceLimits(workspaces)
	if u.previewLimits != nil {
		if err := u.previewLimits.CheckBoot(ctx, row.OrganizationID, row.ID, cpuMillis, memoryMiB); err != nil {
			u.markError(ctx, row, err)
			return Response{}, err
		}
	}
	// Reserve from BOOTING on, so concurrent boots see each other.
	row.CPUMillis, row.MemoryMiB = &cpuMillis, &memoryMiB
	if err := u.environments.Update(ctx, *row); err != nil {
		return Response{}, fmt.Errorf("reserve environment resources: %w", err)
	}

	endpoints, bootErr := u.bootEnvironment(ctx, row, workspaces, execlib.BranchName(row.TicketID), runMode, target)
	if bootErr != nil {
		u.markError(ctx, row, bootErr)
		return Response{}, bootErr
	}
	if err := u.environments.ReplaceEndpoints(ctx, row.ID, endpoints); err != nil {
		u.markError(ctx, row, err)
		return Response{}, fmt.Errorf("persist endpoints: %w", err)
	}

	envshared.ClearBootPhase(ctx, u.environments, row.ID)

	row.Status = domainenvironment.StatusRunning
	row.LastError = ""
	if err := u.environments.Update(ctx, *row); err != nil {
		return Response{}, fmt.Errorf("mark running: %w", err)
	}
	envshared.PublishEnvironmentChanged(ctx, u.broadcast, row.TicketID, row.ID, string(row.Status), "")
	return Response{EnvironmentID: row.ID, Status: string(row.Status)}, nil
}

func (u *UseCase) markError(ctx context.Context, row *domainenvironment.Environment, err error) {
	envshared.ClearBootPhase(ctx, u.environments, row.ID)
	row.Status = domainenvironment.StatusError
	row.LastError = err.Error()
	_ = u.environments.Update(ctx, *row)
	envshared.PublishEnvironmentChanged(ctx, u.broadcast, row.TicketID, row.ID, string(row.Status), row.LastError)
}

type bootPhaseReporter func(domainenvironment.Phase)

// resolveWorkspaces mirrors resources/environments/create.resolveWorkspaces — keep both in sync.
// A shared home is blocked until the legacy services/projects and services/workspace
// contracts move to interfaces.*; see
// docs/source/service/flows/orchestrator/environment-workspace-resolution.md.
func (u *UseCase) resolveWorkspaces(ctx context.Context, ticketID string) ([]proclib.Workspace, variable.RunMode, variable.ValueTarget, error) {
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

	workspaces := make([]proclib.Workspace, 0, len(links))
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

func (u *UseCase) resolveOne(ctx context.Context, projectID string, link vcs.RepositoryLink, repo vcs.Repository, ticketID string, valueTarget variable.ValueTarget) (proclib.Workspace, *proclib.GateFailure, error) {
	owner, name, err := execlib.SplitFullName(repo.FullName)
	if err != nil {
		return proclib.Workspace{}, nil, fmt.Errorf("link %s: %w", link.ID, err)
	}
	ws := proclib.Workspace{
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

func (u *UseCase) bootEnvironment(ctx context.Context, row *domainenvironment.Environment, workspaces []proclib.Workspace, branchName string, runMode variable.RunMode, target variable.ValueTarget) ([]domainenvironment.Endpoint, error) {
	environmentID := row.ID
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

	// Every unit spec is built before anything boots. It is pure computation, so a
	// spec that cannot be built fails while nothing is running — which matters more
	// now than it did, because Provision is all-or-nothing and there is no partial
	// group left behind to roll back.
	decl := u.ecosystems.Declaration()
	units := make([]ecosystem.Unit, 0, len(workspaces))
	plans := make([]servicePlan, 0, len(workspaces))
	for _, ws := range workspaces {
		key := envshared.ServiceName(envshared.Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		u1, plan, err := u.unitSpecFor(environmentID, row.TicketID, ws, key, bindings[key], peerEnv, nki, branchName, decl)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		units = append(units, u1)
		plans = append(plans, plan)
	}

	spec := ecosystem.Spec{Name: environmentID, Units: units, TTL: remainingEnvironmentTTL(row.ExpiresAt, time.Now())}
	if decl.Supports(ecosystem.CapLabels) {
		spec.Labels = envshared.EnvironmentLabels(environmentID)
	}

	envshared.ReportBootPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhaseProvisioning)

	provisioned, err := u.ecosystems.Provision(ctx, spec)
	if err != nil {
		// A ref can come back on a failure nobody could observe, and then it is the
		// only handle to what may still be running.
		if provisioned.Ref != "" {
			_ = u.ecosystems.Destroy(ctx, provisioned.Ref)
		}
		return nil, err
	}
	destroy := func() { _ = u.ecosystems.Destroy(ctx, provisioned.Ref) }

	// Setting each unit up is independent and slow — clone, SETUP, supervisor — so
	// it still runs concurrently. What changed is that booting no longer does.
	type setupResult struct {
		key   string
		ref   ecosystem.UnitRef
		ports []envshared.PublishedPort
		err   error
	}
	results := make([]setupResult, len(plans))
	var wg sync.WaitGroup
	for i, plan := range plans {
		booted, ok := provisioned.Unit(plan.key)
		if !ok {
			destroy()
			return nil, fmt.Errorf("%s: provisioned ecosystem has no unit by that name", plan.key)
		}
		wg.Add(1)
		go func(idx int, plan servicePlan, booted ecosystem.ProvisionedUnit) {
			defer wg.Done()
			var report bootPhaseReporter
			if plan.key == entryKey {
				report = func(phase domainenvironment.Phase) {
					envshared.ReportBootPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, phase)
				}
			}
			ports, err := u.setupService(ctx, environmentID, plan, booted, runMode, report)
			results[idx] = setupResult{key: plan.key, ref: booted.Ref, ports: ports, err: err}
		}(i, plan, booted)
	}
	wg.Wait()

	var firstErr error
	var entryReady bool
	endpoints := make([]domainenvironment.Endpoint, 0)
	for i, res := range results {
		if res.err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", res.key, res.err)
		}
		if res.err != nil {
			continue
		}
		ws := workspaces[i]
		slugs, err := envshared.DeclaredNkiServiceSlugs(envshared.Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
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
					// Face slug (not the unit name): multi-face shares one unit and
					// host port; distinct names are required to persist each route.
					ContainerName: slug,
					HostPort:      pub.HostPort,
					ContainerPort: pub.ContainerPort,
					ContainerRef:  string(res.ref),
				})
				break
			}
		}
		if res.key == entryKey {
			entryReady = true
		}
	}
	if firstErr != nil {
		destroy()
		return nil, firstErr
	}
	if !entryReady {
		destroy()
		return nil, fmt.Errorf("entry service %q did not boot", entryKey)
	}

	entry, ok := provisioned.Unit(entryKey)
	if !ok {
		destroy()
		return nil, fmt.Errorf("entry service %q is not in the provisioned ecosystem", entryKey)
	}
	envshared.ReportBootPhase(ctx, u.environments, u.broadcast, row.TicketID, row.ID, domainenvironment.PhaseWaiting)

	if err := envshared.WaitEnvironmentReady(ctx, u.executorFor(entry.Ref), int(entryPort), healthPath, u.cfg.ReadinessTimeout); err != nil {
		destroy()
		return nil, err
	}

	// No release step. The legacy port needed one — "drop this unit from the group
	// without stopping it" — because the caller held a live group object. Here the
	// caller holds refs and the service owns the ecosystem, so letting go is simply
	// returning. Teardown finds it later by the same ref.
	return envshared.OrderEndpointsEntryLast(endpoints, entryKey), nil
}

// remainingEnvironmentTTL is how long the VM may live: until the row expires,
// in whole minutes, 1..1440. A row without an expiry leaves the provider's
// default (zero), never a one-minute VM.
func remainingEnvironmentTTL(expiresAt *time.Time, now time.Time) time.Duration {
	if expiresAt == nil {
		return 0
	}
	remaining := expiresAt.Sub(now)
	minutes := int64(1)
	if remaining > 0 {
		minutes = int64((remaining + time.Minute - 1) / time.Minute)
	}
	if minutes > 1440 {
		minutes = 1440
	}
	return time.Duration(minutes) * time.Minute
}

func resourceLimits(workspaces []proclib.Workspace) (int, int) {
	var cpuMillis, memoryMiB int
	for _, ws := range workspaces {
		limits := envshared.LimitsFromNaokifile(ws.Naoki.MergedWorkflowsEnvironment())
		cpuMillis += limits.CPUMillis
		memoryMiB += limits.MemoryMiB
	}
	return cpuMillis, memoryMiB
}

// servicePlan is what setting one unit up needs, computed before anything booted.
type servicePlan struct {
	key        string
	ws         proclib.Workspace
	portSpecs  []naokifile.PortSpec
	workingDir string
	meta       envshared.MetaEnvInput
}

// unitSpecFor builds one unit's spec, asking only for what decl says the driver
// honours.
//
// Aliases are the one that matters here and they are not cosmetic. A workspace
// declares one service slug per ${nki.service.<name>.port} token, PeerServiceEnv
// turns each slug into an in-ecosystem URL (http://<slug>:<port>), and only the
// FIRST slug becomes the unit's name. Every other slug exists only as an alias, so
// on a driver without CapAliases those names do not resolve. Measured on real
// NAOKIFILEs: two of five declare three slugs on one unit and reference all three.
//
// Dropping them is what happens today — the microVM mapper never reads Aliases and
// the wire has no field for them — so this preserves behaviour and moves the
// decision to where a reader will find it. Refusing instead would take those
// environments down; that trade is a product decision, not this function's.
func (u *UseCase) unitSpecFor(
	environmentID string,
	ticketID string,
	ws proclib.Workspace,
	serviceKey string,
	binding envshared.ServiceBinding,
	peerEnv map[string]string,
	nki *envshared.NkiResolver,
	branchName string,
	decl ecosystem.Declaration,
) (ecosystem.Unit, servicePlan, error) {
	portSpecs := binding.PortSpec
	if len(portSpecs) == 0 {
		return ecosystem.Unit{}, servicePlan{}, fmt.Errorf("ports: no assigned host ports for %s", serviceKey)
	}
	spec, err := envshared.BootConfig(environmentID, ws, serviceKey, peerEnv, portSpecs)
	if err != nil {
		return ecosystem.Unit{}, servicePlan{}, err
	}

	if decl.Supports(ecosystem.CapAliases) {
		aliases, err := envshared.DeclaredNkiServiceSlugs(envshared.Service{ShortName: ws.ShortName, Naoki: ws.Naoki})
		if err != nil {
			return ecosystem.Unit{}, servicePlan{}, err
		}
		spec.Aliases = aliases
	}
	if !decl.Supports(ecosystem.CapBootCommand) {
		// The keep-alive waits for the supervisor pid file. A unit that boots its
		// own init does not need it, and a driver that cannot carry the field would
		// drop it anyway. WorkingDir travels with Command under one capability.
		spec.Command = nil
		spec.WorkingDir = ""
	}
	if !decl.Supports(ecosystem.CapLabels) {
		spec.Labels = nil
	}

	envshared.ApplyPreviewRuntimeEnv(spec.Env, envshared.PreviewRuntimeInput{
		RouteID:           binding.RouteID,
		EnvironmentDomain: u.cfg.EnvironmentDomain,
		PublicBaseURL:     u.cfg.PublicBaseURL,
	})
	// Ticket identity for the workload (external resource naming / git compare).
	// Overlays win; nkfile/local paths never call this with a ticket id.
	meta := envshared.MetaEnvInput{
		TicketID:   ticketID,
		BranchBase: ws.Branch,
		BranchHead: branchName,
	}
	envshared.ApplyMetaEnv(spec.Env, meta)
	if err := phases.PrepareSpec(&spec, nki); err != nil {
		return ecosystem.Unit{}, servicePlan{}, err
	}

	return spec, servicePlan{
		key:        serviceKey,
		ws:         ws,
		portSpecs:  portSpecs,
		workingDir: envshared.EffectiveWorkspaceDir(spec),
		meta:       meta,
	}, nil
}

// executorFor binds a unit ref to the service so the setup steps keep taking a
// handle they can run one command in.
func (u *UseCase) executorFor(ref ecosystem.UnitRef) unit.Executor {
	return boundUnit{provisioner: u.ecosystems, ref: ref}
}

type boundUnit struct {
	provisioner Provisioner
	ref         ecosystem.UnitRef
}

func (b boundUnit) Exec(ctx context.Context, argv []string, workdir string) (unit.Result, error) {
	res, err := b.provisioner.Exec(ctx, b.ref, ecosystem.Command{Argv: argv, WorkDir: workdir})
	if err != nil {
		return unit.Result{}, err
	}
	return res, nil
}

// setupService does everything that happens to one unit after it is up: clear the
// ephemeral workspace, clone into it, run SETUP (and BUILD when asked), start the
// RUN supervisor, and report where its ports landed.
//
// None of it provisions or tears anything down, which is why it takes a
// ProvisionedUnit and an executor rather than a driver. Its predecessor booted the
// unit first and did all of this after; splitting the two is what let booting
// become one atomic call for the whole environment.
func (u *UseCase) setupService(
	ctx context.Context,
	environmentID string,
	plan servicePlan,
	booted ecosystem.ProvisionedUnit,
	runMode variable.RunMode,
	report bootPhaseReporter,
) ([]envshared.PublishedPort, error) {
	if report == nil {
		report = func(domainenvironment.Phase) {}
	}
	ws := plan.ws
	wsEnv := u.executorFor(booted.Ref)
	wsPath := plan.workingDir
	phase := phases.Booted{Key: plan.key, Pod: wsEnv, WorkingDir: wsPath}

	// Platform-only from here to the SETUP call: the workspace is ephemeral storage
	// that gets cleared and populated from VCS. The nkfile devtool bind-mounts the
	// developer's real working tree and must never reach this code.
	repoKey := ws.Owner + "/" + ws.Name
	if res, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf("rm -rf %s/* %s/.[!.]* %s/..?* 2>/dev/null || true", wsPath, wsPath, wsPath)},
		"/",
	); err != nil {
		return nil, fmt.Errorf("clear workspace: %w", err)
	} else if res.ExitCode != 0 {
		return nil, fmt.Errorf("clear workspace exit %d", res.ExitCode)
	}

	cloneURL, err := ws.Provider.InstallationCloneURL(ctx, ws.Owner, ws.Name)
	if err != nil {
		return nil, fmt.Errorf("clone url: %w", err)
	}
	report(domainenvironment.PhaseCloning)
	if err := execlib.BootstrapWorkspace(ctx, wsEnv, repoKey, ws.Branch, cloneURL, plan.meta.BranchHead, wsPath); err != nil {
		return nil, err
	}
	if err := execlib.MaterializeRemoteBranch(ctx, wsEnv, repoKey, plan.meta.BranchHead, wsPath); err != nil {
		return nil, err
	}
	if err := u.ensureExecutionPR(ctx, environmentID, ws, plan.meta.BranchHead); err != nil {
		return nil, err
	}

	values := phases.ScriptValues{
		EnvValues:    envshared.EnvValuesWithMeta(ws.Env.EnvValues, plan.meta),
		SecretValues: ws.Env.SecretValues,
	}
	report(domainenvironment.PhaseInstalling)
	if err := u.runBootScript(ctx, phase, ws, naokifile.SetupScriptName, values); err != nil {
		return nil, err
	}
	if runMode == variable.RunModeBuildStart {
		report(domainenvironment.PhaseBuilding)
		if err := u.runBootScript(ctx, phase, ws, naokifile.BuildScriptName, values); err != nil {
			return nil, err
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
			return nil, errors.New("naokifile missing WORKFLOWS.SCRIPTS.START (and RUN fallback)")
		}
		return nil, errors.New("naokifile missing WORKFLOWS.SCRIPTS.RUN")
	}
	report(domainenvironment.PhaseStarting)
	if err := phases.StartSupervisor(ctx, phase, run); err != nil {
		return nil, err
	}

	return phases.PublishedPortsFrom(booted.Address, plan.portSpecs)
}

// runBootScript runs an optional boot-time script (SETUP, BUILD). A NAOKIFILE that
// declares no such script is not an error here — the platform boots repos that have
// nothing to build. A non-zero exit is.
func (u *UseCase) runBootScript(ctx context.Context, booted phases.Booted, ws proclib.Workspace, name string, values phases.ScriptValues) error {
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

func (u *UseCase) ensureExecutionPR(ctx context.Context, environmentID string, ws proclib.Workspace, branchName string) error {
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
