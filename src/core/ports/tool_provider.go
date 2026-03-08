package ports

import (
	"context"
	"encoding/json"

	"naokiagents/core/domain/tool"
)

type ToolProvider interface {
	Execute(ctx context.Context, toolName string, args json.RawMessage) (ToolResult, error)
	ListTools() []tool.Tool
}
