package output

import (
	"context"
	"encoding/json"
	"errors"
)

// LLMAgent is the output port for a multi-turn, tool-using LLM
// conversation. It is the EXECUTION worker's seam onto the model: a
// single SendMessage call submits the running conversation plus the
// tool catalog and returns the assistant's next move (text, tool calls,
// or a stop reason). Iteration is the caller's responsibility — the
// port is one round trip; the agent loop in
// `usecases/tickets/execution/loop` drives it.
//
// Sibling of [LLMClient] by intent. EVALUATION and DECOMPOSITION are
// single-turn and never call tools, so they keep the narrow LLMClient
// surface; widening that port to carry tool-use plumbing would force
// every existing caller to know about a feature they never use. New
// use cases that need tool-use implement LLMAgent.
//
// Implementations must be safe for concurrent use from multiple
// goroutines.
type LLMAgent interface {
	// SendMessage submits the current conversation (msgs) plus the
	// available tools to the provider and returns one assistant turn.
	// The returned LLMAgentResponse may carry text content, one or
	// more tool calls, or both; FinishReason classifies why the model
	// stopped.
	//
	// opts.Model, when empty, selects an adapter-defined default.
	// Temperature and MaxTokens zero-values mean "adapter default" —
	// they are not passed through as literal zeros.
	SendMessage(
		ctx context.Context,
		msgs []LLMMessage,
		tools []ToolSchema,
		opts LLMAgentOptions,
	) (LLMAgentResponse, error)

	// ModelLimits returns the per-model context-window and max-output
	// caps the loop uses to decide when to compact / give up. An
	// unknown model returns a zero-value [ModelLimits]; the caller is
	// expected to fall back to a conservative default.
	ModelLimits(model string) ModelLimits
}

// ToolSchema describes one tool the agent may call. Schema is a
// JSON-Schema (draft-07) describing the tool's argument object.
type ToolSchema struct {
	Name        string
	Description string
	Schema      json.RawMessage
}

// LLMAgentOptions tunes a single SendMessage call. Zero values mean
// "adapter default" — see [LLMAgent.SendMessage].
type LLMAgentOptions struct {
	Model       string
	Temperature float64
	MaxTokens   int
}

// LLMAgentResponse is one assistant turn returned by SendMessage.
type LLMAgentResponse struct {
	// Content is the assistant's textual reply for this turn. It may
	// be empty when the model emitted only tool calls.
	Content string

	// ToolCalls is the (possibly empty) list of tools the model wants
	// to invoke before producing its next turn. When non-empty,
	// FinishReason is FinishToolUse.
	ToolCalls []LLMToolCall

	// FinishReason classifies why the model stopped this turn.
	FinishReason FinishReason

	// Usage accounts for tokens consumed by this single SendMessage
	// call. Zero-valued if the provider did not report usage.
	Usage LLMTokenUsage

	// ReasoningContent is the provider-emitted thinking trace for
	// reasoning/thinking-mode models. Callers that store the assistant
	// turn back into the message history should echo this verbatim on
	// LLMMessage.ReasoningContent — DeepSeek thinking mode rejects
	// follow-up requests when it's missing.
	ReasoningContent string
}

// LLMToolCall is one tool the model wants to invoke. ID is the
// provider-assigned identifier the caller must echo back when
// submitting the tool result on the next turn.
type LLMToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

// FinishReason classifies why one SendMessage turn ended.
type FinishReason string

const (
	// FinishStop — the model emitted an end-of-turn signal with no
	// pending tool calls.
	FinishStop FinishReason = "stop"

	// FinishLength — the model hit the per-turn output cap before
	// emitting an end-of-turn signal.
	FinishLength FinishReason = "length"

	// FinishToolUse — the model paused to call one or more tools; the
	// caller must execute them and submit their results on the next
	// turn.
	FinishToolUse FinishReason = "tool_use"

	// FinishRefusal — the model declined the request (provider safety
	// filter or explicit refusal). The loop treats this as terminal.
	FinishRefusal FinishReason = "refusal"
)

// ModelLimits captures a model's per-call ceilings.
type ModelLimits struct {
	// ContextWindow is the maximum total tokens (prompt + completion)
	// the model accepts in one call.
	ContextWindow int

	// MaxOutput is the maximum tokens the model may emit in one
	// response.
	MaxOutput int
}

// Sentinel errors returned by [LLMAgent] implementations. Adapters wrap
// provider errors with these so the loop can branch with errors.Is to
// decide between retry, give-up, and terminal-failure paths.
var (
	// ErrLLMTransient classifies an error the loop may retry — network
	// blip, 429, 5xx with Retry-After, etc.
	ErrLLMTransient = errors.New("llm: transient provider error")

	// ErrLLMPermanent classifies a non-retryable provider error — 400,
	// 401, 403, malformed response.
	ErrLLMPermanent = errors.New("llm: permanent provider error")

	// ErrLLMContextTooLong classifies a "prompt too long" error
	// returned by the provider. The loop reacts by truncating /
	// compacting the conversation rather than retrying as-is.
	ErrLLMContextTooLong = errors.New("llm: context too long")

	// ErrLLMRefusal classifies a provider safety refusal that arrived
	// as an HTTP error rather than a structured response. Terminal.
	ErrLLMRefusal = errors.New("llm: refused by provider")
)
