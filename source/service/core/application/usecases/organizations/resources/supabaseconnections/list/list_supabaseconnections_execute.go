package list

import (
	"context"
	"errors"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, errors.New("organization_id is required")
	}
	rows, err := u.repository.ListConnections(ctx, cmd.OrganizationID)
	return Response{Connections: rows}, err
}
