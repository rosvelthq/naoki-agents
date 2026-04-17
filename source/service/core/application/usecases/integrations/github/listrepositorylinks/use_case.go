package listrepositorylinks

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

var ErrProjectNotFound = errors.New("project not found in this organization")

type UseCase struct {
	projects output.ProjectRepository
	links    output.VCSRepositoryLinkRepository
}

func NewUseCase(projects output.ProjectRepository, links output.VCSRepositoryLinkRepository) *UseCase {
	return &UseCase{projects: projects, links: links}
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
	raw, err := u.links.ListByProject(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list repository links: %w", err)
	}
	out := make([]Link, 0, len(raw))
	for _, l := range raw {
		out = append(out, Link{
			ID:              l.ID,
			ProjectID:       l.ProjectID,
			InstallationID:  l.InstallationID,
			Provider:        string(l.Provider),
			RepoID:          l.RepoID,
			RepoFullName:    l.RepoFullName,
			CreatedByUserID: l.CreatedByUserID,
			CreatedAt:       l.CreatedAt,
		})
	}
	return Response{Links: out}, nil
}
