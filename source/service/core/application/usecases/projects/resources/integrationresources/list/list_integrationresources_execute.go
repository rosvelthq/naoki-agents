package list

import (
	"context"
	"errors"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" {
		return Response{}, errors.New("organization_id and project_id are required")
	}
	rows, err := u.repository.ListProjectLinks(ctx, cmd.OrganizationID, cmd.ProjectID)
	return Response{Links: rows}, err
}
