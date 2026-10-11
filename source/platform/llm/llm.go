// Package llm is the vocabulary every caller of a language model shares:
// messages, tool calls, tool schemas, token usage and the client contract a
// provider implements. It is mechanism without domain: nothing here knows
// about tickets, organizations or billing, and it imports only the standard
// library, so any service of the new tree can speak to a model.
//
// The legacy output port re-exports these
// types under their old names (output.LLMMessage = llm.Message, ...), so the
// old tree compiles unchanged while it moves over.
package llm

import (
	"context"
	"encoding/json"
	"errors"
)

// Client is what a provider implements. Single-turn callers use Complete;
// multi-turn tool loops use SendMessage.
//
// Implementations must be safe for concurrent use from multiple goroutines.
type Client interface {
	Complete(ctx context.Context, messages []Message, opts CompleteOptions) (CompleteResult, error)

	SendMessage(
		ctx context.Context,
		msgs []Message,
		tools []ToolSchema,
		opts SendOptions,
	) (SendResponse, error)

	ModelLimits(model string) ModelLimits
}

// Role distinguishes who authored a given message in the prompt.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// ContentPart is one segment of a multimodal message. When ContentParts is
// empty, adapters use Content (legacy text-only path).
type ContentPart struct {
	Type      string // "text" | "image"
	Text      string
	ImageURL  string
	ImageB64  string
	MediaType string
}

// Message is one turn in a conversation. ToolCalls is non-empty only on
// assistant turns where the model paused to invoke tools. Tool-result turns
// use Role "tool:<call_id>".
type Message struct {
	Role             Role
	Content          string
	ContentParts     []ContentPart
	ToolCalls        []ToolCall
	ReasoningContent string
}

// CompleteOptions tunes a single Complete call. Zero values mean adapter default.
type CompleteOptions struct {
	Model          string
	Temperature    float64
	MaxTokens      int
	ReusablePrefix bool
}

// SendOptions tunes a single SendMessage call.
type SendOptions struct {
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
}

// CompleteResult is the successful response to Complete.
type CompleteResult struct {
	Content string
	Usage   TokenUsage
}

// SendResponse is one assistant turn returned by SendMessage.
type SendResponse struct {
	Content          string
	ToolCalls        []ToolCall
	FinishReason     FinishReason
	Usage            TokenUsage
	ReasoningContent string
}

// ToolCall is one tool the model wants to invoke.
type ToolCall struct {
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

// TokenUsage accounts for tokens consumed by one LLM call.
//
// CacheReadTokens and CacheCreationTokens report prompt-cache activity where the
// provider exposes it (0 otherwise). They are informational: PromptTokens already
// reflects only the non-cached input billed for this call.
type TokenUsage struct {
	Model               string
	PromptTokens        int
	CompletionTokens    int
	TotalTokens         int
	CacheReadTokens     int
	CacheCreationTokens int
}

// Sentinel errors for SendMessage implementations and strict model routing.
var (
	ErrTransient             = errors.New("llm: transient provider error")
	ErrPermanent             = errors.New("llm: permanent provider error")
	ErrContextTooLong        = errors.New("llm: context too long")
	ErrRefusal               = errors.New("llm: refused by provider")
	ErrUnknownProvider       = errors.New("llm: unknown model provider")
	ErrProviderNotConfigured = errors.New("llm: provider not configured")
)
