package core

import (
	"context"

	"naokiagents/service/core/application/unit"
)

type toolsCtxKey struct{}
type readerCtxKey struct{}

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

// WithReader attaches the identity of one agent-loop run. Native pod file
// tools use it to protect a read-modify-write sequence from stale writes.
func WithReader(ctx context.Context, reader string) context.Context {
	if reader == "" {
		return ctx
	}
	return context.WithValue(ctx, readerCtxKey{}, reader)
}

// ReaderFrom returns the agent-loop identity used by native pod file tools.
func ReaderFrom(ctx context.Context) string {
	reader, _ := ctx.Value(readerCtxKey{}).(string)
	return reader
}
