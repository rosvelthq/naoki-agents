package upsert

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/actionrun"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	projectID := strings.TrimSpace(cmd.ProjectID)
	kindStr := strings.TrimSpace(cmd.ActionKind)
	if projectID == "" || kindStr == "" {
		return Response{}, fmt.Errorf("projectID and actionKind are required")
	}

	p, err := u.projects.GetByID(ctx, projectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project not found")
	}

	kind := actionrun.ActionKind(kindStr)
	if !knownKind(kind) {
		return Response{}, fmt.Errorf("unknown action kind %q", kindStr)
	}

	saved, err := u.bindings.UpsertBinding(ctx, actionrun.Binding{
		ProjectID:  projectID,
		ActionKind: kind,
		Enabled:    cmd.Enabled,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{ActionKind: string(saved.ActionKind), Enabled: saved.Enabled}, nil
}

func knownKind(kind actionrun.ActionKind) bool {
	for _, e := range actionrun.Catalog() {
		if e.Kind == kind {
			return true
		}
	}
	return false
}
