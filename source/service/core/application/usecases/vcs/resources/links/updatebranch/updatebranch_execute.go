package updatebranch

import (
	"context"
	"errors"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.LinkID == "" || cmd.Branch == "" {
		return Response{}, errors.New("project id, link id, and branch are required")
	}

	proj, err := u.projects.GetByID(ctx, cmd.ProjectID)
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

	if err := u.links.UpdateDefaultBranch(ctx, cmd.LinkID, cmd.Branch); err != nil {
		return Response{}, fmt.Errorf("update default branch: %w", err)
	}
	return Response{}, nil
}
