package core

import (
	"context"

	"naokiagents/services/agentruntime/tools/unit"
)

type toolsCtxKey struct{}

// WithWorkspaceTools attaches the injected tool endpoint for workspace-bound runs.
func WithWorkspaceTools(ctx context.Context, tools unit.Tools) context.Context {
	if tools == nil {
		return ctx
	}
	return context.WithValue(ctx, toolsCtxKey{}, tools)
}

// WorkspaceToolsFrom returns Tools injected at the ExecuteWorkspace boundary.
func WorkspaceToolsFrom(ctx context.Context) unit.Tools {
	t, _ := ctx.Value(toolsCtxKey{}).(unit.Tools)
	return t
}
