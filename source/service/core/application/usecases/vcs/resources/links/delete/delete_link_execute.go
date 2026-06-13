package delete

import (
	"context"
	"errors"
	"fmt"

	unlinkbroadcast "naokiagents/service/core/application/usecases/vcs/resources/links/delete/library"
)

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
