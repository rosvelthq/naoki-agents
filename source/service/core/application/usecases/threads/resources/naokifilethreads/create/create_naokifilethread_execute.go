package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.RepositoryID == "" {
		return Response{}, fmt.Errorf("organization_id, project_id and repository_id are required")
	}
	row, err := u.threads.CreateThread(ctx, output.NaokifileThread{
		OrganizationID: cmd.OrganizationID,
		ProjectID:      cmd.ProjectID,
		RepositoryID:   cmd.RepositoryID,
		Title:          cmd.Title,
		CreatedBy:      cmd.CreatedBy,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{Thread: *row}, nil
}
