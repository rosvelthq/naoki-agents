package create

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	resolveenv "naokiagents/service/core/application/services/projects"
	boot "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, errors.New("create_environment: ticket_id is required")
	}

	ws, projectID, orgID, err := u.resolveWorkspaces(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	entry := envshared.EntryWorkspace(ws)

	// ImageDigest is an informational snapshot; a zero-config development boot has
	// no evaluated image (entry.Build == nil), so leave it empty in that case.
	imageDigest := ""
	if entry.Build != nil {
		imageDigest = entry.Build.Digest
	}

	row, err := u.lifecycle.Provision(ctx, interfaces.EnvironmentProvisionRequest{
		OrganizationID: orgID,
		ProjectID:      projectID,
		TicketID:       cmd.TicketID,
		RepositoryID:   entry.Repo.ID,
		Branch:         entry.Branch,
		ImageDigest:    imageDigest,
		CreatedBy:      cmd.CreatedBy,
		TTL:            u.cfg.TTL,
	})
	if err != nil {
		return Response{}, err
	}

	return Response{
		ID:        row.ID,
		TicketID:  row.TicketID,
		ProjectID: row.ProjectID,
		Status:    string(row.Status),
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}, nil
}

// resolveWorkspaces mirrors boot.UseCase.resolveWorkspaces — keep both in sync.
func (u *UseCase) resolveWorkspaces(ctx context.Context, ticketID string) ([]proclib.WorkspaceEnv, string, string, error) {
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
	return workspaces, tracker.ProjectID, tracker.OrganizationID, nil
}

func (u *UseCase) resolveOne(ctx context.Context, projectID string, link vcs.RepositoryLink, repo vcs.Repository, ticketID string, valueTarget variable.ValueTarget) (proclib.WorkspaceEnv, *proclib.GateFailure, error) {
	// Mirrors boot.UseCase.resolveOne, including the development zero-config
	// fallback — keep both in sync. This runs at provision time; the boot job
	// re-resolves at boot time.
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
		build = nil
	}
	ws.Build = build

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
		hostPort := boot.DevHostPortFor(ticketID, ws.ShortName)
		ws.Naoki = boot.SynthesizeZeroConfigNaokifile(ws.ShortName, hostPort, 0)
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
		return ws, gate, nil
	}
	ws.Env = envRes
	return ws, nil, nil
}
