package ports

import (
	"encoding/json"
	"errors"

	"naokiagents/core/domain/job"
)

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
	IsArtifact       bool          // true = tool result or code block that should survive compaction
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
	CostUSD          float64 // computed by the adapter after each call
}

type FinishReason string

const (
	FinishStop      FinishReason = "stop"
	FinishToolCalls FinishReason = "tool_calls"
	FinishLength    FinishReason = "length"
	FinishError     FinishReason = "error"
)

// --- Tool types ---

type ToolResult struct {
	Success bool
	Output  string
	Error   string
}

// --- LLM options ---

type LLMOptions struct {
	Model       string // explicit model name override
	Temperature float64
	MaxTokens   int
	Cache       *CacheConfig // optional prompt caching hints
}

// CacheConfig controls provider-agnostic prompt caching hints.
type CacheConfig struct {
	CacheSystemPrompt   bool // mark the system prompt as cacheable
	CacheRecentMessages int  // number of trailing user/assistant turns to cache
}

// --- Model limits ---

// ModelLimits describes the token capacity of a model.
type ModelLimits struct {
	ContextWindow int // total input+output token budget
	MaxOutput     int // max tokens the model can generate in one response
}

// Thresholds derives compaction / warning bands from the context window.
func (l ModelLimits) Thresholds() ModelThresholds {
	w := l.ContextWindow
	return ModelThresholds{
		SoftBudget: int64(float64(w) * 0.60),
		HardBudget: int64(float64(w) * 0.80),
		MaxBudget:  int64(w),
	}
}

// ModelThresholds are the derived token-usage bands for a model.
type ModelThresholds struct {
	SoftBudget int64
	HardBudget int64
	MaxBudget  int64
}

// --- Auth types ---

type Account struct {
	ID    string
	Name  string
	Email string
}

// --- Logger types ---

type Field struct {
	Key   string
	Value any
}

func F(key string, value any) Field {
	return Field{Key: key, Value: value}
}

// --- Resolution engine types ---

var ErrIssueReturned = errors.New("issue should be returned to the author")

// ExecutionResult is the minimal result returned by a ResolutionEngine.
type ExecutionResult struct {
	Status     job.Status
	TokensUsed int64
}
