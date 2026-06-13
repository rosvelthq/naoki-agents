package upsert

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/domain/projectenv"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if !envNameRE.MatchString(cmd.Name) {
		return Response{}, fmt.Errorf("invalid env name: %q", cmd.Name)
	}

	p, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, cmd.ProjectID)
	}

	if err := u.envs.Upsert(ctx, projectenv.Env{
		ProjectID: p.ID,
		Name:      cmd.Name,
		Value:     cmd.Value,
	}); err != nil {
		return Response{}, fmt.Errorf("upsert env: %w", err)
	}

	return Response{Name: cmd.Name, Value: cmd.Value}, nil
}
