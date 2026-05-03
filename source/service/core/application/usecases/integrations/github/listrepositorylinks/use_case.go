package listrepositorylinks

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var ErrProjectNotFound = errors.New("project not found in this organization")

type UseCase struct {
	projects      output.ProjectRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
) *UseCase {
	return &UseCase{projects: projects, links: links, installations: installations}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" {
		return Response{}, errors.New("organization and project are required")
	}
	proj, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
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
			ID:              l.ID,
			ProjectID:       l.ProjectID,
			InstallationID:  repo.InstallationID,
			Provider:        string(provider),
			RepoID:          repo.RepositoryRID,
			RepoFullName:    repo.FullName,
			CreatedByUserID: l.CreatedByUserID,
			CreatedAt:       l.CreatedAt,
		})
	}
	return Response{Links: out}, nil
}
