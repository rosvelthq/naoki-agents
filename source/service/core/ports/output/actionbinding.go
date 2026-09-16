package output

import (
	"context"

	"naokiagents/service/core/domain/actionrun"
)

// ActionBindingRepository persists per-project Action enablement.
type ActionBindingRepository interface {
	ListBindingsByProject(ctx context.Context, projectID string) ([]actionrun.Binding, error)
	UpsertBinding(ctx context.Context, binding actionrun.Binding) (*actionrun.Binding, error)
	GetBinding(ctx context.Context, projectID string, kind actionrun.ActionKind) (*actionrun.Binding, error)
}
