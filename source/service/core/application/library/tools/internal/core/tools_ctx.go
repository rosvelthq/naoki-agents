package core

import (
	"context"

	"naokiagents/service/core/ports/output/pod"
)

type toolsCtxKey struct{}

// WithWorkspaceTools attaches injected pod.Tools for workspace-bound runs.
func WithWorkspaceTools(ctx context.Context, tools pod.Tools) context.Context {
	if tools == nil {
		return ctx
	}
	return context.WithValue(ctx, toolsCtxKey{}, tools)
}

// WorkspaceToolsFrom returns Tools injected at the ExecuteWorkspace boundary.
func WorkspaceToolsFrom(ctx context.Context) pod.Tools {
	t, _ := ctx.Value(toolsCtxKey{}).(pod.Tools)
	return t
}
