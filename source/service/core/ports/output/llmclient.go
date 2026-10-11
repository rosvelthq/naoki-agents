package output

import "naokiagents/platform/llm"

// The language-model vocabulary lives in naokiagents/platform/llm, where the
// new tree can reach it. These are its legacy names: aliases, so a value of
// either name is the same type and the old tree compiles unchanged.

// LLMClient is the output port for language-model providers. Single-turn
// callers use Complete; multi-turn tool loops use SendMessage.
type LLMClient = llm.Client

// LLMMessageRole distinguishes who authored a given message in the prompt.
type LLMMessageRole = llm.Role

const (
	LLMRoleSystem    = llm.RoleSystem
	LLMRoleUser      = llm.RoleUser
	LLMRoleAssistant = llm.RoleAssistant
)

// LLMContentPart is one segment of a multimodal message.
type LLMContentPart = llm.ContentPart

// LLMMessage is one turn in a conversation. Tool-result turns use Role
// "tool:<call_id>".
type LLMMessage = llm.Message

// LLMCompleteOptions tunes a single Complete call.
type LLMCompleteOptions = llm.CompleteOptions

// LLMSendOptions tunes a single SendMessage call.
type LLMSendOptions = llm.SendOptions

// LLMCompleteResult is the successful response to Complete.
type LLMCompleteResult = llm.CompleteResult

// LLMSendResponse is one assistant turn returned by SendMessage.
type LLMSendResponse = llm.SendResponse

// LLMToolCall is one tool the model wants to invoke.
type LLMToolCall = llm.ToolCall

// ToolSchema describes one tool the agent may call.
type ToolSchema = llm.ToolSchema

// FinishReason classifies why one SendMessage turn ended.
type FinishReason = llm.FinishReason

const (
	FinishStop    = llm.FinishStop
	FinishLength  = llm.FinishLength
	FinishToolUse = llm.FinishToolUse
	FinishRefusal = llm.FinishRefusal
)

// ModelLimits captures the usable context window for one model.
type ModelLimits = llm.ModelLimits

// LLMTokenUsage accounts for tokens consumed by one LLM call.
type LLMTokenUsage = llm.TokenUsage

// Sentinel errors for SendMessage implementations and strict model routing.
// The same values as llm's, so errors.Is matches either name.
var (
	ErrLLMTransient             = llm.ErrTransient
	ErrLLMPermanent             = llm.ErrPermanent
	ErrLLMContextTooLong        = llm.ErrContextTooLong
	ErrLLMRefusal               = llm.ErrRefusal
	ErrLLMUnknownProvider       = llm.ErrUnknownProvider
	ErrLLMProviderNotConfigured = llm.ErrProviderNotConfigured
)
