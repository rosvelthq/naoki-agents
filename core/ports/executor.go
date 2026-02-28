package ports

import "codara/core/domain"

// ToolExecutor is the port for executing a single tool call (implemented by adapters/system).
type ToolExecutor interface {
	Execute(call domain.ToolCall) domain.ToolResult
}
