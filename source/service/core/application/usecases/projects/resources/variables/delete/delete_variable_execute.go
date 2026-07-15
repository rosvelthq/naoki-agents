package delete

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	target, err := variable.ParseValueTarget(cmd.ValueTarget)
	if err != nil {
		return Response{}, err
	}
	p, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", project.ErrNotFound, cmd.ProjectID)
	}
	ok, err := u.links.ExistsByProjectAndRepository(ctx, p.ID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("check repository link: %w", err)
	}
	if !ok {
		return Response{}, fmt.Errorf("%w: repository %s project %s", variable.ErrRepositoryNotLinked, cmd.RepositoryID, p.ID)
	}
	if err := u.vars.Delete(ctx, p.ID, cmd.RepositoryID, cmd.Name, target); err != nil {
		return Response{}, fmt.Errorf("delete variable: %w", err)
	}
	return Response{}, nil
}
