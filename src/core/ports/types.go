package ports

import "encoding/json"

// --- LLM types ---

type MessageRole string

const (
	RoleSystem    MessageRole = "system"
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleTool      MessageRole = "tool"
)

type LLMMessage struct {
	Role             MessageRole
	Content          string
	ToolCallID       string        // set when Role == RoleTool
	ToolCalls        []LLMToolCall // set when Role == RoleAssistant and model requests tool calls
	ReasoningContent string        // set when Role == RoleAssistant (DeepSeek reasoner thinking output)
}

type LLMToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type LLMResponse struct {
	Content          string
	ToolCalls        []LLMToolCall
	Usage            TokenUsage
	FinishReason     FinishReason
	ReasoningContent string // DeepSeek reasoner thinking output
}

type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

type FinishReason string

const (
	FinishStop       FinishReason = "stop"
	FinishToolCalls  FinishReason = "tool_calls"
	FinishLength     FinishReason = "length"
	FinishError      FinishReason = "error"
)

// --- Tool types ---

type ToolResult struct {
	Success bool
	Output  string
	Error   string
}

// --- LLM options ---

type LLMOptions struct {
	Model       string  // explicit model name override
	Temperature float64
	MaxTokens   int
}
