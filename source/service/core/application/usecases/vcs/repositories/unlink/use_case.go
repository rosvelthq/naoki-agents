package unlinkrepository

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	unlinkbroadcast "naokiagents/service/core/application/usecases/vcs/repositories/unlink/library"
	"naokiagents/service/core/ports/output"
)

var ErrProjectNotFound = errors.New("project not found in this organization")
var ErrLinkNotFound = errors.New("repository link not found")

type UseCase struct {
	projects  output.ProjectRepository
	links     output.VCSRepositoryLinkRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{projects: projects, links: links, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.LinkID == "" {
		return Response{}, errors.New("organization, project and link id are required")
	}

	proj, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrProjectNotFound
	}

	link, err := u.links.GetByID(ctx, cmd.LinkID)
	if err != nil {
		return Response{}, fmt.Errorf("get link: %w", err)
	}
	if link == nil || link.ProjectID != cmd.ProjectID {
		return Response{}, ErrLinkNotFound
	}

	repositoryID := link.RepositoryID
	if err := u.links.Remove(ctx, cmd.LinkID); err != nil {
		return Response{}, fmt.Errorf("remove link: %w", err)
	}

	_ = u.broadcast.Publish(ctx, unlinkbroadcast.RepositoryLinkDeleted{
		ProjectID:    cmd.ProjectID,
		RepositoryID: repositoryID,
	})

	return Response{}, nil
}
