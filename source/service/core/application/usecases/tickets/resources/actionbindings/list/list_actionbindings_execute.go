package list

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/actionrun"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	projectID := strings.TrimSpace(cmd.ProjectID)
	if projectID == "" {
		return Response{}, fmt.Errorf("projectID is required")
	}
	p, err := u.projects.GetByID(ctx, projectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project not found")
	}

	stored, err := u.bindings.ListBindingsByProject(ctx, projectID)
	if err != nil {
		return Response{}, err
	}
	byKind := map[actionrun.ActionKind]actionrun.Binding{}
	for _, b := range stored {
		byKind[b.ActionKind] = b
	}

	catalog := actionrun.Catalog()
	items := make([]Item, 0, len(catalog))
	for _, entry := range catalog {
		item := Item{
			ActionKind:     string(entry.Kind),
			Title:          entry.Title,
			Description:    entry.Description,
			Trigger:        entry.Trigger,
			DefaultEnabled: entry.DefaultEnabled,
			Enabled:        entry.DefaultEnabled,
		}
		if b, ok := byKind[entry.Kind]; ok {
			item.Enabled = b.Enabled
			item.Bound = true
		}
		items = append(items, item)
	}
	return Response{Items: items}, nil
}
