package provision

import (
	"context"
	"errors"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.AssignmentID == "" {
		return Response{}, errors.New("organization_id and assignment_id are required")
	}
	return Response{}, u.service.ProvisionAssignment(ctx, cmd.OrganizationID, cmd.AssignmentID)
}
