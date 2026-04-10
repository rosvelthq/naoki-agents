package output

import (
	"context"

	"naokiagents/core/ports"
)

// ContextManager tracks conversation history and compacts it when the
// token budget is exceeded.
type ContextManager interface {
	AddMessage(msg ports.LLMMessage)
	AddToolResult(msg ports.LLMMessage)
	RecordUsage(usage ports.TokenUsage)
	Messages() []ports.LLMMessage
	ShouldCompact() bool
	Compact(ctx context.Context) error
	TokensUsed() int64
	CompactionCount() int
}
