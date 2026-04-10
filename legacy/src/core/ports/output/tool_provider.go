package output

import (
	"context"
	"encoding/json"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

type ToolProvider interface {
	Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error)
	ListTools() []tool.Tool
}
