package output

import "context"

// LLMClient is the output port for sending a prompt to a language-model
// provider and receiving its textual response. It is intentionally narrow:
// single-turn completion with a static list of messages, no tool calls,
// no streaming. Later lanes (Decomposition, Execution, Code Review) that
// need richer shapes — tool use, streaming, cached system prompts — extend
// this port rather than fork a parallel one.
//
// Implementations must be safe for concurrent use from multiple goroutines.
type LLMClient interface {
	// Complete submits messages to the configured provider and returns the
	// assistant's response text along with token-usage accounting.
	//
	// opts.Model, when empty, selects an adapter-defined default. Temperature
	// and MaxTokens zero-values mean "adapter default" — they are not passed
	// through as literal zeros.
	Complete(ctx context.Context, messages []LLMMessage, opts LLMCompleteOptions) (LLMCompleteResult, error)
}

// LLMMessageRole distinguishes who authored a given message in the prompt.
type LLMMessageRole string

const (
	LLMRoleSystem    LLMMessageRole = "system"
	LLMRoleUser      LLMMessageRole = "user"
	LLMRoleAssistant LLMMessageRole = "assistant"
)

// LLMMessage is one turn in a conversation submitted to an [LLMClient]
// or [LLMAgent]. The shape is shared so the loop in execution can carry
// tool-use turns without forking a parallel message type.
//
// ToolCalls is non-empty only on assistant turns where the model paused
// to invoke tools (FinishToolUse). The loop must re-send those original
// tool_calls verbatim alongside the matching tool-result turns —
// OpenAI-compatible providers reject tool messages without the
// preceding assistant tool_calls.
//
// Tool-result turns are encoded by setting Role to ToolResultRole(callID)
// (see the LLMAgent adapter). Single-turn LLMClient callers leave both
// extension fields zero and the adapter ignores them.
type LLMMessage struct {
	Role      LLMMessageRole
	Content   string
	ToolCalls []LLMToolCall

	// ReasoningContent carries the provider-emitted chain-of-thought
	// trace for an assistant turn produced by a reasoning/thinking
	// model. Some providers (e.g. DeepSeek thinking-mode) require it
	// to be echoed verbatim on subsequent turns. Adapters that don't
	// surface a thinking trace leave it empty.
	ReasoningContent string
}

// LLMCompleteOptions tunes a single Complete call. Zero values mean
// "adapter default" — see [LLMClient.Complete].
type LLMCompleteOptions struct {
	// Model is the provider-specific model identifier (e.g.
	// "claude-sonnet-4-6"). Empty selects the adapter's default.
	Model string

	// Temperature is the sampling temperature. Zero means adapter default.
	Temperature float64

	// MaxTokens caps the number of tokens the model may emit in its
	// response. Zero means adapter default.
	MaxTokens int
}

// LLMCompleteResult is the successful response to [LLMClient.Complete].
type LLMCompleteResult struct {
	// Content is the assistant's textual reply. Empty only when the provider
	// returned a structurally-valid but empty completion.
	Content string

	// Usage accounts for tokens consumed. Zero-valued if the provider did
	// not report usage.
	Usage LLMTokenUsage
}

// LLMTokenUsage accounts for tokens consumed by one [LLMClient.Complete]
// call. Populated by the adapter; zero values mean "not reported".
type LLMTokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int

	// CostUSD is the adapter's best-effort price estimate in US dollars
	// for this single call, derived from its internal price table. Zero
	// when the adapter does not have pricing data for the chosen model.
	CostUSD float64
}
