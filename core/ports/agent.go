package ports

import "codara/core/lib/chat"

// Agent is the port for agent completion (implemented by adapters/*/agent: anthropic, claudecode, gemini, mock).
// Complete returns a structured Response that may contain text, tool_use parts, or both.
type Agent interface {
	Complete(ctx *chat.ContextManager) (*chat.Response, error)
}
