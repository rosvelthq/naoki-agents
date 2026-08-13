package disconnect

import (
	"context"
	"errors"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ConnectionID == "" {
		return Response{}, errors.New("organization_id and connection_id are required")
	}
	return Response{}, u.repository.DisconnectConnection(ctx, cmd.OrganizationID, cmd.ConnectionID)
}
