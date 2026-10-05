// Package history builds provider-facing history from conversations rows.
package history

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// MissingToolResult is the sole provider-facing repair used for an unfinished
// tool call. It is deliberately independent of the old chat/session/agentic
// paths, which each used a different text.
const MissingToolResult = `{"ok":false,"error":"missing tool result"}`

// InterruptedTurnNote tells the model that the user stopped the previous turn
// on purpose, so it does not resume what was cut. Same convention as Claude
// Code ("[Request interrupted by user]", a user message in the transcript);
// Codex does the same with a developer message after its turn_aborted event.
// A user message, not a system one: providers such as Gemini lift system
// messages out of the history, and the note must stay where it happened.
const InterruptedTurnNote = "[Request interrupted by user]"

// Options controls provider-specific replay behavior.
type Options struct {
	// Attachments enriches user messages with image parts (or the no-vision
	// placeholder) after their rows are decoded. Nil disables attachment work.
	Attachments interfaces.MessageAttachmentsService
	// Model is passed to Attachments when it applies image attachments.
	Model string
	// IncludeReasoning forwards reasoning text in LLMMessage.ReasoningContent.
	// This is opt-in because only the current chat provider path replays it.
	IncludeReasoning bool
}

// Build turns the ordered rows returned by Conversations.Tail into messages
// suitable for an LLM provider.
func Build(ctx context.Context, rows []conversations.Message, opts Options) ([]output.LLMMessage, error) {
	rows = trimCutTurn(rows)
	attachments, err := listAttachments(ctx, rows, opts.Attachments)
	if err != nil {
		return nil, err
	}

	interrupted, lastOfTurn, err := interruptedTurns(rows)
	if err != nil {
		return nil, err
	}

	decoded := make([]output.LLMMessage, 0, len(rows)+len(interrupted))
	for i, row := range rows {
		if row.Type == conversations.TypeToolResult && row.Redacted() {
			return nil, fmt.Errorf("history: message %q: %w", row.ID, conversations.ErrRedacted)
		}

		message, include, err := decodeRow(ctx, row, attachments, opts)
		if err != nil {
			return nil, err
		}
		if include {
			decoded = append(decoded, message)
		}
		if turn := turnOf(row); interrupted[turn] && lastOfTurn[turn] == i {
			decoded = append(decoded, output.LLMMessage{Role: output.LLMRoleUser, Content: InterruptedTurnNote})
		}
	}
	return repairToolHistory(decoded), nil
}

// turnOf is the turn a row belongs to: its turn_id, or its own id for the user
// row that opened the turn.
func turnOf(row conversations.Message) string {
	if row.TurnID != nil && *row.TurnID != "" {
		return *row.TurnID
	}
	return row.ID
}

// interruptedTurns finds the turns a user stopped (turn_ended{interrupted}) and
// the index of each turn's last row. The note goes after that row, not where
// the event sits: rows migrated from the old chat carry the event before the
// turn's response, and a note there would split the turn and its tool round.
func interruptedTurns(rows []conversations.Message) (map[string]bool, map[string]int, error) {
	interrupted := map[string]bool{}
	last := make(map[string]int, len(rows))
	for i, row := range rows {
		last[turnOf(row)] = i
		if row.Type != conversations.TypeEvent {
			continue
		}
		var view conversations.EventView
		if err := row.Payload.DecodeView(&view); err != nil {
			return nil, nil, decodeError(row, "view", err)
		}
		if view.Kind == conversations.EventTurnEnded && view.Status == conversations.TurnInterrupted {
			interrupted[turnOf(row)] = true
		}
	}
	return interrupted, last, nil
}

// trimCutTurn drops the leading rows of a turn whose opening row is outside
// the window. Tail keeps the newest rows, so in a long thread the window can
// start mid-turn — with an agent reply or a tool result whose user message fell
// off. Providers expect the history to open on a user turn (the session hotfix
// #337 guaranteed it). A turn is cut exactly when its TurnID names a row that
// is not in the window — a response that opened its own turn names itself, so
// it is always kept, as are rows outside any turn. A whole thread never changes.
func trimCutTurn(rows []conversations.Message) []conversations.Message {
	inWindow := make(map[string]bool, len(rows))
	for _, row := range rows {
		inWindow[row.ID] = true
	}
	for i, row := range rows {
		if row.TurnID == nil || *row.TurnID == "" || inWindow[*row.TurnID] {
			return rows[i:]
		}
	}
	// The whole window is one turn longer than the window: keep it rather
	// than replay nothing, dropping only the leading orphan tool results.
	for i, row := range rows {
		if row.Type != conversations.TypeToolResult {
			return rows[i:]
		}
	}
	return nil
}

func decodeRow(ctx context.Context, row conversations.Message, attachments map[string][]thread.MessageAttachment, opts Options) (output.LLMMessage, bool, error) {
	switch row.Type {
	case conversations.TypeUser:
		var view conversations.UserView
		if err := row.Payload.DecodeView(&view); err != nil {
			return output.LLMMessage{}, false, decodeError(row, "view", err)
		}
		message := output.LLMMessage{Role: output.LLMRoleUser, Content: view.Text}
		if atts := attachments[row.ID]; len(atts) > 0 {
			if err := opts.Attachments.ApplyToUserMessage(ctx, &message, atts, opts.Model); err != nil {
				return output.LLMMessage{}, false, fmt.Errorf("history: apply attachments to message %q: %w", row.ID, err)
			}
		}
		return message, true, nil
	case conversations.TypeAssistant:
		var view conversations.AssistantView
		if err := row.Payload.DecodeView(&view); err != nil {
			return output.LLMMessage{}, false, decodeError(row, "view", err)
		}
		message := output.LLMMessage{Role: output.LLMRoleAssistant, Content: view.Text}

		// Redaction removes only Payload.LLM. A response without calls remains
		// replayable because its visible text is all the provider needs; calls
		// instead need their redacted arguments, so fail rather than replaying an
		// incomplete tool round.
		if row.Redacted() {
			if len(view.Calls) > 0 {
				return output.LLMMessage{}, false, fmt.Errorf("history: message %q: %w", row.ID, conversations.ErrRedacted)
			}
			return message, true, nil
		}
		if len(view.Calls) == 0 && len(row.Payload.LLM) == 0 {
			return message, true, nil
		}

		var llm conversations.AssistantLLM
		if err := row.Payload.DecodeLLM(&llm); err != nil {
			return output.LLMMessage{}, false, decodeError(row, "llm", err)
		}
		if len(llm.Calls) != len(view.Calls) {
			return output.LLMMessage{}, false, fmt.Errorf("history: assistant message %q has %d view calls and %d llm calls", row.ID, len(view.Calls), len(llm.Calls))
		}
		if opts.IncludeReasoning {
			message.ReasoningContent = llm.Reasoning
		}
		for i := range view.Calls {
			if llm.Calls[i].ID != view.Calls[i].ID {
				return output.LLMMessage{}, false, fmt.Errorf("history: assistant message %q call %d id differs between view and llm", row.ID, i)
			}
			message.ToolCalls = append(message.ToolCalls, output.LLMToolCall{
				ID:               llm.Calls[i].ID,
				Name:             view.Calls[i].Name,
				Arguments:        llm.Calls[i].Arguments,
				ThoughtSignature: llm.Calls[i].ThoughtSignature,
			})
		}
		return message, true, nil
	case conversations.TypeToolResult:
		if row.ToolCallID == nil || *row.ToolCallID == "" {
			return output.LLMMessage{}, false, fmt.Errorf("history: tool_result message %q has no tool_call_id", row.ID)
		}
		var llm conversations.ToolResultLLM
		if err := row.Payload.DecodeLLM(&llm); err != nil {
			return output.LLMMessage{}, false, decodeError(row, "llm", err)
		}
		return output.LLMMessage{Role: output.LLMMessageRole("tool:" + *row.ToolCallID), Content: llm.Output}, true, nil
	case conversations.TypeEvent:
		var view conversations.EventView
		if err := row.Payload.DecodeView(&view); err != nil {
			return output.LLMMessage{}, false, decodeError(row, "view", err)
		}
		switch view.Kind {
		case conversations.EventNudge:
			return output.LLMMessage{Role: output.LLMRoleUser, Content: view.Text}, true, nil
		case conversations.EventNotice:
			return output.LLMMessage{Role: output.LLMRoleSystem, Content: view.Text}, true, nil
		default:
			return output.LLMMessage{}, false, nil
		}
	default:
		return output.LLMMessage{}, false, fmt.Errorf("history: unsupported message type %q", row.Type)
	}
}

func listAttachments(ctx context.Context, rows []conversations.Message, service interfaces.MessageAttachmentsService) (map[string][]thread.MessageAttachment, error) {
	if service == nil {
		return nil, nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Type == conversations.TypeUser && row.ID != "" {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	attachments, err := service.ListForMessages(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("history: list attachments: %w", err)
	}
	return attachments, nil
}

func decodeError(row conversations.Message, part string, err error) error {
	return fmt.Errorf("history: decode %s for message %q: %w", part, row.ID, err)
}

// repairToolHistory keeps each assistant tool round contiguous and inserts one
// deterministic result for every call whose stored result is absent.
func repairToolHistory(messages []output.LLMMessage) []output.LLMMessage {
	out := make([]output.LLMMessage, 0, len(messages))
	var pending *pendingRound
	flush := func() {
		if pending == nil {
			return
		}
		out = append(out, pending.assistant)
		for _, call := range pending.assistant.ToolCalls {
			if result, ok := pending.results[call.ID]; ok {
				out = append(out, result)
				continue
			}
			out = append(out, output.LLMMessage{Role: output.LLMMessageRole("tool:" + call.ID), Content: MissingToolResult})
		}
		pending = nil
	}

	for _, message := range messages {
		if message.Role == output.LLMRoleAssistant && len(message.ToolCalls) > 0 {
			flush()
			pending = &pendingRound{assistant: message, results: make(map[string]output.LLMMessage, len(message.ToolCalls))}
			continue
		}
		if pending != nil && strings.HasPrefix(string(message.Role), "tool:") {
			id := strings.TrimPrefix(string(message.Role), "tool:")
			if pending.hasCall(id) {
				pending.results[id] = message
				continue
			}
		}
		flush()
		out = append(out, message)
	}
	flush()
	return out
}

type pendingRound struct {
	assistant output.LLMMessage
	results   map[string]output.LLMMessage
}

func (r *pendingRound) hasCall(id string) bool {
	for _, call := range r.assistant.ToolCalls {
		if call.ID == id {
			return true
		}
	}
	return false
}
