package ports

import "codara/core/domain"

// CompletionPort is the port for LLM completion (implemented by adapters/anthropic, adapters/gemini).
type CompletionPort interface {
	Complete(ctx *domain.ContextManager) (string, error)
}
