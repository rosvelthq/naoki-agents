package upsert

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if !variable.ValidName(cmd.Name) {
		return Response{}, fmt.Errorf("invalid variable name: %q", cmd.Name)
	}
	if cmd.Value == "" {
		return Response{}, fmt.Errorf("value is required")
	}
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

	v := variable.Variable{
		ProjectID:    p.ID,
		RepositoryID: cmd.RepositoryID,
		Name:         cmd.Name,
		ValueTarget:  target,
		Sensitive:    cmd.Sensitive,
		Value:        cmd.Value,
	}
	if err := u.vars.Upsert(ctx, v, []variable.ValueTarget{target}); err != nil {
		return Response{}, fmt.Errorf("upsert variable: %w", err)
	}

	resp := Response{
		Name:        cmd.Name,
		Sensitive:   cmd.Sensitive,
		ValueTarget: string(target),
	}
	if !cmd.Sensitive {
		resp.Value = cmd.Value
	}
	return resp, nil
}
