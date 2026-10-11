package output

import (
	"context"
	"encoding/json"
	"errors"
)

// LLMClient is the output port for language-model providers. Single-turn
// callers use Complete; multi-turn tool loops use SendMessage.
//
// Implementations must be safe for concurrent use from multiple goroutines.
type LLMClient interface {
	Complete(ctx context.Context, messages []LLMMessage, opts LLMCompleteOptions) (LLMCompleteResult, error)

	SendMessage(
		ctx context.Context,
		msgs []LLMMessage,
		tools []ToolSchema,
		opts LLMSendOptions,
	) (LLMSendResponse, error)

	ModelLimits(model string) ModelLimits
}

// LLMMessageRole distinguishes who authored a given message in the prompt.
type LLMMessageRole string

const (
	LLMRoleSystem    LLMMessageRole = "system"
	LLMRoleUser      LLMMessageRole = "user"
	LLMRoleAssistant LLMMessageRole = "assistant"
)

// LLMContentPart is one segment of a multimodal message. When ContentParts is
// empty, adapters use Content (legacy text-only path).
type LLMContentPart struct {
	Type      string // "text" | "image"
	Text      string
	ImageURL  string
	ImageB64  string
	MediaType string
}

// LLMMessage is one turn in a conversation. ToolCalls is non-empty only on
// assistant turns where the model paused to invoke tools. Tool-result turns
// use Role "tool:<call_id>" (see adapters/llmclient/deepseek ToolResultRole).
type LLMMessage struct {
	Role             LLMMessageRole
	Content          string
	ContentParts     []LLMContentPart
	ToolCalls        []LLMToolCall
	ReasoningContent string
}

// LLMCompleteOptions tunes a single Complete call. Zero values mean adapter default.
type LLMCompleteOptions struct {
	Model          string
	Temperature    float64
	MaxTokens      int
	ReusablePrefix bool
}

// LLMSendOptions tunes a single SendMessage call.
type LLMSendOptions struct {
	Model          string
	Temperature    float64
	MaxTokens      int
	ReusablePrefix bool
	// OnContentDelta, when set, requests provider streaming and invokes the
	// callback for each incremental text chunk. Nil keeps the non-streaming path
	// unless OnToolCallStarted is also set.
	OnContentDelta func(delta string)
	// OnToolCallStarted fires once per tool call as soon as the stream exposes
	// both id and name — before argument tokens finish. Lets UIs show the tool
	// chip while large write/edit payloads are still generating.
	OnToolCallStarted func(id, name string)
	// ReasoningLevel overrides the model's catalogue default for this call:
	// LOW | MEDIUM | HIGH, the canonical dial each adapter maps to its own
	// wire format. Empty keeps the model default, which is the right choice
	// whenever the caller has nothing to say.
	//
	// It exists because the cost of thinking is per call, not per model: the
	// same model reading one file to change a colour and planning a refactor
	// should not pay the same. Adapters whose model advertises no reasoning
	// levels ignore it rather than inventing one.
	ReasoningLevel string
}

// LLMCompleteResult is the successful response to Complete.
type LLMCompleteResult struct {
	Content string
	Usage   LLMTokenUsage
}

// LLMSendResponse is one assistant turn returned by SendMessage.
type LLMSendResponse struct {
	Content          string
	ToolCalls        []LLMToolCall
	FinishReason     FinishReason
	Usage            LLMTokenUsage
	ReasoningContent string
}

// LLMToolCall is one tool the model wants to invoke.
type LLMToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
	// ThoughtSignature is provider opaque state (Gemini 3 functionCall parts).
	// Empty for providers that do not emit it. Must round-trip when present.
	ThoughtSignature string
}

// ToolSchema describes one tool the agent may call.
type ToolSchema struct {
	Name        string
	Description string
	Schema      json.RawMessage
}

// FinishReason classifies why one SendMessage turn ended.
type FinishReason string

const (
	FinishStop    FinishReason = "stop"
	FinishLength  FinishReason = "length"
	FinishToolUse FinishReason = "tool_use"
	FinishRefusal FinishReason = "refusal"
)

// ModelLimits captures the usable context window for one model.
type ModelLimits struct {
	ContextWindow int
}

// LLMTokenUsage accounts for tokens consumed by one LLM call.
//
// CacheReadTokens and CacheCreationTokens report prompt-cache activity where the
// provider exposes it (0 otherwise). They are informational: PromptTokens already
// reflects only the non-cached input billed for this call.
type LLMTokenUsage struct {
	Model               string
	PromptTokens        int
	CompletionTokens    int
	TotalTokens         int
	CacheReadTokens     int
	CacheCreationTokens int
}

// Sentinel errors for SendMessage implementations and strict model routing.
var (
	ErrLLMTransient             = errors.New("llm: transient provider error")
	ErrLLMPermanent             = errors.New("llm: permanent provider error")
	ErrLLMContextTooLong        = errors.New("llm: context too long")
	ErrLLMRefusal               = errors.New("llm: refused by provider")
	ErrLLMUnknownProvider       = errors.New("llm: unknown model provider")
	ErrLLMProviderNotConfigured = errors.New("llm: provider not configured")
)
