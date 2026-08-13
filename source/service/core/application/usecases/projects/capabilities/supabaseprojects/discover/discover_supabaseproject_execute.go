package discover

import (
	"context"
	"errors"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ConnectionID == "" {
		return Response{}, errors.New("organization_id and connection_id are required")
	}
	orgs, projects, err := u.service.Discover(ctx, cmd.OrganizationID, cmd.ConnectionID)
	return Response{Organizations: orgs, Projects: projects}, err
}
