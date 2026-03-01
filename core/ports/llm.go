package ports

import "codara/core/lib/chat"

// CompletionPort is the port for LLM completion (implemented by adapters/anthropic, adapters/gemini, etc.).
type CompletionPort interface {
	Complete(ctx *chat.ContextManager) (string, error)
}
