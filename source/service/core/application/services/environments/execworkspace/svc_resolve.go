package execworkspace

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/application/library/preflightgate"
)

func (s *service) Resolve(ctx context.Context, in interfaces.ResolveExecWorkspaceInput) (interfaces.ExecWorkspace, *interfaces.PreflightFailure, error) {
	projectID, link, repo, ticketID, valueTarget := in.ProjectID, in.Link, in.Repo, in.TicketID, in.ValueTarget
	owner, name, err := execbranch.SplitFullName(repo.FullName)
	if err != nil {
		return interfaces.ExecWorkspace{}, nil, fmt.Errorf("link %s: %w", link.ID, err)
	}
	ws := interfaces.ExecWorkspace{
		Repo: repo, Owner: owner, Name: name, ShortName: name,
		Branch: preflightgate.LinkDefaultBranch(link.DefaultBranch),
	}
	inst, err := s.installations.GetByID(ctx, repo.InstallationID)
	if err != nil {
		return ws, nil, fmt.Errorf("get installation %s: %w", repo.InstallationID, err)
	}
	if inst == nil {
		return ws, nil, fmt.Errorf("installation %s not found", repo.InstallationID)
	}
	provider, err := s.vcs.ForInstallation(ctx, inst.InstallationRID)
	if err != nil {
		return ws, nil, fmt.Errorf("vcs provider: %w", err)
	}
	ws.Provider = provider
	ws.InstallationRID = inst.InstallationRID

	build, err := s.imageBuilds.GetLatest(ctx, repo.ID)
	if err != nil {
		return ws, nil, fmt.Errorf("repo image lookup %s: %w", repo.FullName, err)
	}
	if gate := preflightgate.MissingRepoImage(build, repo.FullName); gate != nil {
		return ws, gate, nil
	}
	ws.Build = build

	nfBytes, err := s.naokifileRes.Resolve(ctx, repo.ID)
	if err != nil {
		return ws, preflightgate.SetupFailed(repo.FullName, "resolve naokifile", err), nil
	}
	parsed, err := s.naokifilePars.Parse(ctx, nfBytes.Content)
	if err != nil {
		return ws, preflightgate.SetupFailed(repo.FullName, "parse naokifile", err), nil
	}
	ws.Naoki = parsed.Naokifile

	envRes, err := s.envResolver.ResolveRuntime(ctx, interfaces.ResolveRuntimeInput{
		ProjectID: projectID, RepositoryID: repo.ID, ValueTarget: valueTarget, TicketID: ticketID,
		ImageEnv:             ws.Naoki.MergedImageEnvironment(),
		WorkflowsEnv:         ws.Naoki.MergedWorkflowsEnvironment(),
		PerJobOverrides:      in.PerJobOverrides,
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
