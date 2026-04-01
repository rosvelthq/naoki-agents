package ports

import "context"

// ContextManager tracks conversation history and compacts it when the
// token budget is exceeded. Implementations call the LLM to summarise
// older messages while preserving recent turns and artifact messages.
type ContextManager interface {
	// AddMessage appends a message to the conversation history.
	AddMessage(msg LLMMessage)

	// AddToolResult appends a tool-result message, tagged as an artifact.
	AddToolResult(msg LLMMessage)

	// RecordUsage updates the token counter with actual API-reported usage.
	RecordUsage(usage TokenUsage)

	// Messages returns the current conversation (possibly compacted).
	Messages() []LLMMessage

	// ShouldCompact reports whether the conversation exceeds the soft budget.
	ShouldCompact() bool

	// Compact summarises older messages via the LLM and trims the history.
	Compact(ctx context.Context) error

	// TokensUsed returns the current token estimate.
	TokensUsed() int64

	// CompactionCount returns how many times Compact has been called.
	CompactionCount() int
}
