package ports

import "codara/core/lib/chat"

// Agent is the port for agent completion (implemented by adapters/*/agent: anthropic, claudecode, gemini, mock).
type Agent interface {
	Complete(ctx *chat.ContextManager) (string, error)
}
