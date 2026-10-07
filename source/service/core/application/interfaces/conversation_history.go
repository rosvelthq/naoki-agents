package interfaces

import (
	"context"

	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// HistoryOptions tunes how stored rows become provider messages for one turn.
type HistoryOptions struct {
	// Attachments enriches user messages with their images (or the no-vision
	// placeholder). Nil skips attachments.
	Attachments MessageAttachmentsService
	// Model is passed to Attachments to decide vision support.
	Model string
	// IncludeReasoning forwards stored reasoning to the provider.
	IncludeReasoning bool
}

// ConversationHistory is what an agent turn needs from the conversation: the
// newest rows of the thread, and those rows turned into the messages the LLM
// replays. Use cases receive it as a port; the composition root backs it with
// services/conversations and the agent loop's history builder, so no use case
// imports a concrete service.
type ConversationHistory interface {
	Tail(ctx context.Context, q conversations.Tail) ([]conversations.Message, error)
	List(ctx context.Context, q conversations.List) (conversations.Page, error)
	ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error)
	// LatestEvents is the newest event of one kind per thread (the session
	// state a turn injects).
	LatestEvents(ctx context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error)
	GetMessage(ctx context.Context, q conversations.GetMessage) (conversations.Message, error)
	Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error)
	BuildLLMHistory(ctx context.Context, rows []conversations.Message, opts HistoryOptions) ([]output.LLMMessage, error)
	// RepairLLMHistory applies the same in-memory tool-round repair as the
	// flat-row loader without reloading rows.
	RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage
}
