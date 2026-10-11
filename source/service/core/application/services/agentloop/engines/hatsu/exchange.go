package hatsu

import (
	"context"
	"time"

	"naokiagents/service/core/ports/output"
)

// emitExchange reports one provider call for traceability.
//
// Everything here is assembled lazily: the nil check comes first because the
// payload carries the system prompt and the tool names, and building that on
// every iteration of every run — to throw it away when nothing is listening —
// is a cost the untraced path should not pay.
//
// No conversation bodies travel. The messages are already persisted as thread
// messages; copying them would duplicate user content into a second store with
// its own lifetime. What goes out is the request's shape and the raw answer.
func (s *loopState) emitExchange(
	ctx context.Context,
	startedAt time.Time,
	resp *output.LLMSendResponse,
	err error,
) {
	if s.events == nil || s.events.OnLLMExchange == nil {
		return
	}

	ex := output.LLMExchange{
		Iteration:      s.iterations,
		RequestedModel: s.cfg.Model,
		ServedModel:    s.cfg.Model,
		ReasoningLevel: s.cfg.ReasoningLevel,
		MessageCount:   len(s.messages),
		RequestBytes:   s.conversationBytes(),
		LLMElapsed:     s.llmElapsed,
		StartedAt:      startedAt,
	}

	// The system prompt is assembled at runtime from the agent, the project and
	// the skills in play, so the same question can get different answers on
	// different days with nothing in the thread to show why. It is the first
	// message by construction.
	for _, m := range s.messages {
		if m.Role == output.LLMRoleSystem {
			ex.SystemPrompt = m.Content
			break
		}
	}

	// A tool missing from this list is a tool the model could not have called,
	// which is the explanation for a whole class of "why didn't it just…".
	for _, t := range toolSchemas(s.tools) {
		ex.ToolNames = append(ex.ToolNames, t.Name)
	}

	if err != nil {
		ex.Error = err.Error()
	}
	if resp != nil {
		ex.Content = resp.Content
		ex.ReasoningContent = resp.ReasoningContent
		ex.FinishReason = string(resp.FinishReason)
		for _, tc := range resp.ToolCalls {
			ex.ToolCallNames = append(ex.ToolCallNames, tc.Name)
		}
		ex.PromptTokens = resp.Usage.PromptTokens
		ex.CompletionTokens = resp.Usage.CompletionTokens
		ex.TotalTokens = resp.Usage.TotalTokens
		// A gateway or the provider can answer with a different model than the
		// one asked for. That is invisible from the thread and changes both
		// cost and behaviour, so it is worth recording when they disagree.
		if resp.Usage.Model != "" {
			ex.ServedModel = resp.Usage.Model
		}
	}

	s.events.OnLLMExchange(ctx, ex)
}
