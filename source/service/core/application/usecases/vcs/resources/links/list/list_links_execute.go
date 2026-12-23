package list

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, errors.New("organization and project are required")
	}
	proj, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrProjectNotFound
	}
	raw, err := u.links.ListByProjectWithRepo(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list repository links: %w", err)
	}
	out := make([]Link, 0, len(raw))
	// providerByInstallation caches one Installation lookup per unique
	// installation_id seen in the link list, so listing N links over M
	// installations costs M extra queries — not N.
	providerByInstallation := make(map[string]vcs.ProviderKind, 2)
	repoIDs := make([]string, 0, len(raw))
	for _, row := range raw {
		repoIDs = append(repoIDs, row.Repository.ID)
	}
	workspaces, err := u.naokifiles.ListWorkspacesByRepoIDs(ctx, repoIDs)
	if err != nil {
		return Response{}, fmt.Errorf("list naokifile workspaces: %w", err)
	}
	for _, row := range raw {
		l, repo := row.Link, row.Repository
		provider, ok := providerByInstallation[repo.InstallationID]
		if !ok {
			inst, err := u.installations.GetByID(ctx, repo.InstallationID)
			if err != nil {
				return Response{}, fmt.Errorf("get installation %s: %w", repo.InstallationID, err)
			}
			if inst == nil {
				return Response{}, fmt.Errorf("installation %s not found for link %s", repo.InstallationID, l.ID)
			}
			provider = inst.Provider
			providerByInstallation[repo.InstallationID] = provider
		}
		out = append(out, Link{
			ID:                   l.ID,
			ProjectID:            l.ProjectID,
			InstallationID:       repo.InstallationID,
			Provider:             string(provider),
			RepositoryID:         repo.ID,
			RepoID:               repo.RepositoryRID,
			RepoFullName:         repo.FullName,
			DefaultBranch:        l.DefaultBranch,
			CreatedByUserID:      l.CreatedByUserID,
			CreatedAt:            l.CreatedAt,
			NaokifileStatus:      naokifileStatus(workspaces[repo.ID]),
			NaokifileError:       naokifileError(workspaces[repo.ID]),
			NaokifileEvaluatedAt: naokifileEvaluatedAt(workspaces[repo.ID]),
		})
	}
	return Response{Links: out}, nil
}

func naokifileStatus(ws output.NaokifileWorkspace) string {
	if ws.RepoID == "" {
		return string(naokifile.WorkspaceStatusUnconfigured)
	}
	return string(ws.Status)
}

func naokifileError(ws output.NaokifileWorkspace) string {
	return ws.LastError
}

func naokifileEvaluatedAt(ws output.NaokifileWorkspace) *time.Time {
	return ws.EvaluatedAt
}
