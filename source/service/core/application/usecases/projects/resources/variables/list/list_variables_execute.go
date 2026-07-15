package list

import (
	"context"
	"fmt"
	"sort"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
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

	rows, err := u.vars.ListByRepo(ctx, p.ID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("list variables: %w", err)
	}

	items := make([]VariableItem, len(rows))
	for i, v := range rows {
		item := VariableItem{
			Name:        v.Name,
			Sensitive:   v.Sensitive,
			Reference:   v.Reference,
			ValueTarget: string(v.ValueTarget),
		}
		if !v.Sensitive {
			item.Value = v.Value
		}
		items[i] = item
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ValueTarget < items[j].ValueTarget
	})
	return Response{Variables: items}, nil
}
