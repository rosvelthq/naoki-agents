package unlink

import (
	"context"
	"errors"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.ResourceID == "" {
		return Response{}, errors.New("organization, project, and resource are required")
	}
	return Response{}, u.repository.UnlinkProject(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.ResourceID)
}
