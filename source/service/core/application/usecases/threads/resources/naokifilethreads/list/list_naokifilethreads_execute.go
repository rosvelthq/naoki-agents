package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.RepositoryID == "" {
		return Response{}, fmt.Errorf("organization_id, project_id and repository_id are required")
	}
	rows, err := u.threads.ListByScope(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID)
	if err != nil {
		return Response{}, err
	}
	if rows == nil {
		rows = nil
	}
	return Response{Threads: rows}, nil
}
