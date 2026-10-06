package conversationsbridge

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

// TicketToNew maps one legacy ticket message to the single flat row that now
// owns it. turnID is resolved by the repository because it needs bounded
// access to the published tail.
func TicketToNew(m ticket.Message, turnID *string) (conversations.NewMessage, error) {
	base := conversations.NewMessage{
		ID:              m.ID,
		AgentID:         m.AgentID,
		ParentMessageID: m.ParentMessageID,
		TurnID:          turnID,
	}
	if m.Kind == ticket.MessageKindToolResult {
		if m.ToolCallID == nil || strings.TrimSpace(*m.ToolCallID) == "" {
			return conversations.NewMessage{}, fmt.Errorf("conversations bridge: tool result requires tool call id")
		}
		output := m.RehydrateContent()
		// The real output is the preview; the short human summary is only a
		// fallback for rows with no output.
		preview, summary := m.Message, ""
		if strings.TrimSpace(output) != "" {
			preview = conversations.TruncateRunes(output, conversations.MaxResultPreviewRunes)
			if m.Message != preview {
				summary = m.Message
			}
		}
		view := conversations.ToolResultView{Preview: preview, Summary: summary, Card: conversations.ResultCard(output)}
		if m.AccountID != nil {
			view.AnsweredBy = *m.AccountID
			base.AccountID = m.AccountID
		}
		payload, err := conversations.NewPayload(view, conversations.ToolResultLLM{Output: output})
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeToolResult
		base.AgentID = nil
		base.ToolCallID = m.ToolCallID
		base.Payload = payload
		return base, nil
	}

	switch m.Author {
	case ticket.AuthorAgent:
		view := conversations.AssistantView{Text: m.Message}
		llm := conversations.AssistantLLM{}
		for _, call := range m.ToolCalls {
			arguments, err := legacyArguments(call.Arguments)
			if err != nil {
				return conversations.NewMessage{}, err
			}
			view.Calls = append(view.Calls, conversations.CallView{ID: call.ToolCallID, Name: call.Name, Preview: call.HumanPreview,
				Args: conversations.ArgsView(arguments), Interaction: conversations.ParseAskInteraction(call.Name, arguments)})
			llm.Calls = append(llm.Calls, conversations.CallLLM{ID: call.ToolCallID, Arguments: arguments, ThoughtSignature: call.ThoughtSignature})
		}
		var provider any
		if len(llm.Calls) > 0 {
			provider = llm
		}
		payload, err := conversations.NewPayload(view, provider)
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeAssistant
		base.AccountID = nil
		base.Payload = payload
		return base, nil

	case ticket.AuthorSystem:
		payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventNotice, Text: m.Message}, nil)
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeEvent
		base.AccountID = nil
		base.AgentID = nil
		base.Payload = payload
		return base, nil

	case ticket.AuthorUser:
		if m.AccountID == nil || strings.TrimSpace(*m.AccountID) == "" {
			payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventNudge, Text: m.Message}, nil)
			if err != nil {
				return conversations.NewMessage{}, err
			}
			base.Type = conversations.TypeEvent
			base.AccountID = nil
			base.AgentID = nil
			base.Payload = payload
			return base, nil
		}
		payload, err := conversations.NewPayload(conversations.UserView{Text: m.Message}, nil)
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeUser
		base.AccountID = m.AccountID
		base.AgentID = nil
		base.TurnID = nil
		base.Payload = payload
		return base, nil
	default:
		return conversations.NewMessage{}, fmt.Errorf("conversations bridge: unsupported ticket author %q", m.Author)
	}
}

// ChatToNew folds the old chat JSON into the flat payload. One assistant JSON
// object remains one assistant row, including reasoning and ordered calls.
func ChatToNew(m chat.Message, turnID *string) (conversations.NewMessage, error) {
	base := conversations.NewMessage{ID: m.ID, TurnID: turnID}
	switch m.Role {
	case chat.RoleUser:
		var content chat.UserContent
		if err := json.Unmarshal(m.Content, &content); err != nil {
			return conversations.NewMessage{}, fmt.Errorf("conversations bridge: decode chat user: %w", err)
		}
		if m.AccountID == nil || strings.TrimSpace(*m.AccountID) == "" {
			payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventNudge, Text: content.Text}, nil)
			if err != nil {
				return conversations.NewMessage{}, err
			}
			base.Type = conversations.TypeEvent
			base.TurnID = turnID
			base.Payload = payload
			return base, nil
		}
		payload, err := conversations.NewPayload(conversations.UserView{Text: content.Text}, nil)
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeUser
		base.AccountID = m.AccountID
		base.TurnID = nil
		base.Payload = payload
		return base, nil
	case chat.RoleAssistant:
		var content chat.AssistantContent
		if err := json.Unmarshal(m.Content, &content); err != nil {
			return conversations.NewMessage{}, fmt.Errorf("conversations bridge: decode chat assistant: %w", err)
		}
		view := conversations.AssistantView{Text: content.Text}
		llm := conversations.AssistantLLM{Reasoning: content.ReasoningContent}
		for _, call := range content.ToolCalls {
			view.Calls = append(view.Calls, conversations.CallView{ID: call.CallID, Name: call.ToolName,
				Args: conversations.ArgsView(call.Arguments), Interaction: conversations.ParseAskInteraction(call.ToolName, call.Arguments)})
			llm.Calls = append(llm.Calls, conversations.CallLLM{ID: call.CallID, Arguments: call.Arguments, ThoughtSignature: call.ThoughtSignature})
		}
		var provider any
		if llm.Reasoning != "" || len(llm.Calls) > 0 {
			provider = llm
		}
		payload, err := conversations.NewPayload(view, provider)
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeAssistant
		base.Payload = payload
		return base, nil
	case chat.RoleToolResult:
		var content chat.ToolResultContent
		if err := json.Unmarshal(m.Content, &content); err != nil {
			return conversations.NewMessage{}, fmt.Errorf("conversations bridge: decode chat tool result: %w", err)
		}
		if strings.TrimSpace(content.CallID) == "" {
			return conversations.NewMessage{}, fmt.Errorf("conversations bridge: chat tool result requires call id")
		}
		view := conversations.ToolResultView{Preview: conversations.TruncateRunes(content.Output, conversations.MaxResultPreviewRunes), Card: conversations.ResultCard(content.Output)}
		if content.Error != nil {
			view.Error = *content.Error
		}
		payload, err := conversations.NewPayload(view, conversations.ToolResultLLM{Output: content.Output})
		if err != nil {
			return conversations.NewMessage{}, err
		}
		base.Type = conversations.TypeToolResult
		base.ToolCallID = &content.CallID
		base.Payload = payload
		return base, nil
	default:
		return conversations.NewMessage{}, fmt.Errorf("conversations bridge: unsupported chat role %q", m.Role)
	}
}

// TicketRows projects flat rows to the old ticket model. Events with no old
// representation are omitted. Tool names are recovered from the nearest
// preceding unmatched call with the same provider id.
func TicketRows(rows []conversations.Message, threadType conversations.ThreadType) ([]ticket.Message, error) {
	out := make([]ticket.Message, 0, len(rows))
	pendingNames := make(map[string][]string)
	for _, row := range rows {
		m := ticket.Message{
			ID: row.ID, OrganizationID: row.OrganizationID, ThreadID: row.ThreadID,
			ParentMessageID: row.ParentMessageID, AccountID: row.AccountID, AgentID: row.AgentID,
			CreatedAt: row.CreatedAt,
		}
		// The real publication time: queued rows are published after they
		// are created, and the legacy read model orders by it.
		if row.PublishedAt != nil {
			published := *row.PublishedAt
			m.PublishedAt = &published
		}
		switch row.Type {
		case conversations.TypeUser:
			var view conversations.UserView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			m.Author, m.Kind, m.Message = ticket.AuthorUser, ticket.MessageKindProse, view.Text
		case conversations.TypeAssistant:
			var view conversations.AssistantView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			var llm conversations.AssistantLLM
			if len(row.Payload.LLM) > 0 {
				if err := row.Payload.DecodeLLM(&llm); err != nil {
					return nil, rowError(row, err)
				}
			}
			if len(view.Calls) != len(llm.Calls) {
				return nil, fmt.Errorf("conversations bridge: assistant %s call views differ from llm calls", row.ID)
			}
			m.Author, m.Kind, m.Message = ticket.AuthorAgent, ticket.MessageKindAssistant, view.Text
			for i := range view.Calls {
				if view.Calls[i].ID != llm.Calls[i].ID {
					return nil, fmt.Errorf("conversations bridge: assistant %s call order differs", row.ID)
				}
				m.ToolCalls = append(m.ToolCalls, ticket.MessageToolCall{
					ToolCallID: view.Calls[i].ID, Name: view.Calls[i].Name,
					Arguments: legacyArgumentString(llm.Calls[i].Arguments), HumanPreview: view.Calls[i].Preview,
					Position: i, ThoughtSignature: llm.Calls[i].ThoughtSignature,
				})
				pendingNames[view.Calls[i].ID] = append(pendingNames[view.Calls[i].ID], view.Calls[i].Name)
			}
		case conversations.TypeToolResult:
			if row.ToolCallID == nil {
				return nil, fmt.Errorf("conversations bridge: tool result %s has no call id", row.ID)
			}
			var view conversations.ToolResultView
			var llm conversations.ToolResultLLM
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			if err := row.Payload.DecodeLLM(&llm); err != nil {
				return nil, rowError(row, err)
			}
			m.Author, m.Kind, m.Message = ticket.AuthorSystem, ticket.MessageKindToolResult, view.Preview
			if view.Summary != "" {
				m.Message = view.Summary
			}
			m.ToolCallID = copyString(row.ToolCallID)
			m.LLMContent = &llm.Output
			if names := pendingNames[*row.ToolCallID]; len(names) > 0 {
				name := names[len(names)-1]
				m.ToolName = &name
				pendingNames[*row.ToolCallID] = names[:len(names)-1]
			}
		case conversations.TypeEvent:
			var view conversations.EventView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			switch view.Kind {
			case conversations.EventNotice:
				m.Author, m.Kind, m.Message = ticket.AuthorSystem, ticket.MessageKindProse, view.Text
			case conversations.EventNudge:
				m.Author, m.Kind, m.Message = ticket.AuthorUser, ticket.MessageKindProse, view.Text
			default:
				continue
			}
		default:
			return nil, fmt.Errorf("conversations bridge: unsupported row type %q", row.Type)
		}
		m.Significance = significance(m, threadType)
		out = append(out, m)
	}
	return out, nil
}

// ChatRows projects flat rows to the legacy chat JSON. The interruption event
// applies only to the last assistant before it and is not itself projected.
func ChatRows(rows []conversations.Message) ([]chat.Message, error) {
	interrupted := make(map[string]bool)
	lastAssistant := ""
	for _, row := range rows {
		switch row.Type {
		case conversations.TypeUser:
			lastAssistant = ""
		case conversations.TypeAssistant:
			lastAssistant = row.ID
		case conversations.TypeEvent:
			var view conversations.EventView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			if lastAssistant != "" && view.Kind == conversations.EventTurnEnded && view.Status == conversations.TurnInterrupted {
				interrupted[lastAssistant] = true
			}
		}
	}

	out := make([]chat.Message, 0, len(rows))
	for _, row := range rows {
		m := chat.Message{
			ID: row.ID, OrganizationID: row.OrganizationID, ConversationID: row.ThreadID,
			AccountID: row.AccountID, CreatedAt: row.CreatedAt, Interrupted: interrupted[row.ID],
		}
		if row.Position != nil {
			m.Position = *row.Position
		}
		switch row.Type {
		case conversations.TypeUser:
			var view conversations.UserView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			m.Role = chat.RoleUser
			m.Content, _ = json.Marshal(chat.UserContent{Text: view.Text})
		case conversations.TypeAssistant:
			var view conversations.AssistantView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			var llm conversations.AssistantLLM
			if len(row.Payload.LLM) > 0 {
				if err := row.Payload.DecodeLLM(&llm); err != nil {
					return nil, rowError(row, err)
				}
			}
			if len(view.Calls) != len(llm.Calls) {
				return nil, fmt.Errorf("conversations bridge: assistant %s call views differ from llm calls", row.ID)
			}
			content := chat.AssistantContent{Text: view.Text, ReasoningContent: llm.Reasoning}
			for i := range view.Calls {
				if view.Calls[i].ID != llm.Calls[i].ID {
					return nil, fmt.Errorf("conversations bridge: assistant %s call order differs", row.ID)
				}
				content.ToolCalls = append(content.ToolCalls, chat.ToolCallContent{
					CallID: view.Calls[i].ID, ToolName: view.Calls[i].Name,
					Arguments: llm.Calls[i].Arguments, ThoughtSignature: llm.Calls[i].ThoughtSignature,
				})
			}
			m.Role = chat.RoleAssistant
			m.Content, _ = json.Marshal(content)
		case conversations.TypeToolResult:
			if row.ToolCallID == nil {
				return nil, fmt.Errorf("conversations bridge: tool result %s has no call id", row.ID)
			}
			var view conversations.ToolResultView
			var llm conversations.ToolResultLLM
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			if err := row.Payload.DecodeLLM(&llm); err != nil {
				return nil, rowError(row, err)
			}
			var resultErr *string
			if view.Error != "" {
				resultErr = &view.Error
			}
			m.Role = chat.RoleToolResult
			m.Content, _ = json.Marshal(chat.ToolResultContent{CallID: *row.ToolCallID, Output: llm.Output, Error: resultErr})
		case conversations.TypeEvent:
			var view conversations.EventView
			if err := row.Payload.DecodeView(&view); err != nil {
				return nil, rowError(row, err)
			}
			if view.Kind != conversations.EventNudge {
				continue
			}
			m.Role = chat.RoleUser
			m.Content, _ = json.Marshal(chat.UserContent{Text: view.Text})
		default:
			return nil, fmt.Errorf("conversations bridge: unsupported row type %q", row.Type)
		}
		out = append(out, m)
	}
	return out, nil
}

func ReplaceText(row conversations.Message, text string) (conversations.Payload, error) {
	switch row.Type {
	case conversations.TypeUser:
		var view conversations.UserView
		if err := row.Payload.DecodeView(&view); err != nil {
			return conversations.Payload{}, err
		}
		view.Text = text
		return conversations.NewPayload(view, rawLLM(row.Payload))
	case conversations.TypeAssistant:
		var view conversations.AssistantView
		if err := row.Payload.DecodeView(&view); err != nil {
			return conversations.Payload{}, err
		}
		view.Text = text
		return conversations.NewPayload(view, rawLLM(row.Payload))
	case conversations.TypeToolResult:
		var view conversations.ToolResultView
		if err := row.Payload.DecodeView(&view); err != nil {
			return conversations.Payload{}, err
		}
		view.Preview = text
		return conversations.NewPayload(view, rawLLM(row.Payload))
	case conversations.TypeEvent:
		var view conversations.EventView
		if err := row.Payload.DecodeView(&view); err != nil {
			return conversations.Payload{}, err
		}
		if view.Kind != conversations.EventNotice && view.Kind != conversations.EventNudge {
			return conversations.Payload{}, fmt.Errorf("conversations bridge: event %q has no editable text", view.Kind)
		}
		view.Text = text
		return conversations.NewPayload(view, nil)
	default:
		return conversations.Payload{}, fmt.Errorf("conversations bridge: unsupported row type %q", row.Type)
	}
}

// TurnID applies the write rule shared by both legacy repositories: replies
// belong to their parent; every other row belongs to the thread's open turn
// (ThreadState.OpenTurnID, the newest published user row). With neither, nil:
// the service makes a response open its own turn.
func TurnID(parent *string, openTurn string) *string {
	if parent != nil && *parent != "" {
		return copyString(parent)
	}
	if openTurn != "" {
		return &openTurn
	}
	return nil
}

func significance(m ticket.Message, threadType conversations.ThreadType) ticket.Significance {
	if threadType == conversations.ThreadSystem {
		if m.ParentMessageID != nil {
			return ticket.SignificanceLoop
		}
		return ticket.SignificanceTurn
	}
	if m.Kind == ticket.MessageKindToolResult {
		return ticket.SignificanceLoop
	}
	if m.Kind != ticket.MessageKindAssistant || len(m.ToolCalls) == 0 {
		return ticket.SignificanceTurn
	}
	for _, call := range m.ToolCalls {
		if call.Name == "naoki_ask_user" {
			return ticket.SignificanceTurn
		}
	}
	return ticket.SignificanceLoop
}

func legacyArguments(value string) (json.RawMessage, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return json.RawMessage(`{}`), nil
	}
	if json.Valid([]byte(value)) {
		return json.RawMessage(value), nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("conversations bridge: encode non-json arguments: %w", err)
	}
	return encoded, nil
}

func legacyArgumentString(value json.RawMessage) string {
	var text string
	if len(value) > 0 && value[0] == '"' && json.Unmarshal(value, &text) == nil {
		return text
	}
	return string(value)
}

func rawLLM(payload conversations.Payload) any {
	if len(payload.LLM) == 0 {
		return nil
	}
	return json.RawMessage(payload.LLM)
}

func rowError(row conversations.Message, err error) error {
	return fmt.Errorf("conversations bridge: decode message %s: %w", row.ID, err)
}

func copyString(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
