package composition

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	agentloophistory "naokiagents/service/core/application/services/agentloop/history"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// conversationHistory backs interfaces.ConversationHistory: the conversations
// service for the rows, and the agent loop's history builder to turn them into
// provider messages. It lives here because only the composition root may name
// concrete services; the use cases see the port.
type conversationHistory struct {
	conversations.Conversations
}

func (h conversationHistory) BuildLLMHistory(ctx context.Context, rows []conversations.Message, opts interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	return agentloophistory.Build(ctx, rows, agentloophistory.Options{
		Attachments:      opts.Attachments,
		Model:            opts.Model,
		IncludeReasoning: opts.IncludeReasoning,
	})
}

func (conversationHistory) RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage {
	return agentloophistory.RepairToolHistory(messages)
}
