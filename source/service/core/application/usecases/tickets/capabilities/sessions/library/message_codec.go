package library

import (
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// EncodeHint enriches typed persistence beyond the raw LLMMessage.
// NameByCallID / PreviewByCallID are filled by the agent turn (tool registry).
type EncodeHint struct {
	// HumanBody is the UI-safe tool_result body (status / ToHuman); empty → "ok".
	HumanBody string
	// NameByCallID maps tool-call ids to names for the compatibility row.
	NameByCallID map[string]string
	// PreviewByCallID maps tool_call_id → ToHumanString (assistant tool_calls rows).
	PreviewByCallID map[string]string
}

// EncodeLLMMessage maps one agent-loop conversation append onto typed message fields.
func EncodeLLMMessage(msg output.LLMMessage, hint EncodeHint) (ticket.Message, error) {
	role := string(msg.Role)
	if strings.HasPrefix(role, "tool:") {
		callID := strings.TrimPrefix(role, "tool:")
		body := strings.TrimSpace(hint.HumanBody)
		if body == "" {
			body = "ok"
		}
		content := msg.Content
		out := ticket.Message{
			Author:     ticket.AuthorSystem,
			Kind:       ticket.MessageKindToolResult,
			Message:    body,
			LLMContent: &content,
			ToolCallID: &callID,
		}
		if name := strings.TrimSpace(hint.NameByCallID[callID]); name != "" {
			out.ToolName = &name
		}
		return out, nil
	}
	switch msg.Role {
	case output.LLMRoleUser:
		return ticket.Message{
			Author:  ticket.AuthorUser,
			Kind:    ticket.MessageKindProse,
			Message: msg.Content,
		}, nil
	case output.LLMRoleAssistant:
		out := ticket.Message{
			Author:  ticket.AuthorAgent,
			Kind:    ticket.MessageKindAssistant,
			Message: msg.Content,
		}
		for i, tc := range msg.ToolCalls {
			preview := strings.TrimSpace(hint.PreviewByCallID[tc.ID])
			if preview == "" {
				preview = tc.Name
			}
			out.ToolCalls = append(out.ToolCalls, ticket.MessageToolCall{
				ToolCallID:       tc.ID,
				Name:             tc.Name,
				Arguments:        string(tc.Arguments),
				HumanPreview:     preview,
				Position:         i,
				ThoughtSignature: tc.ThoughtSignature,
			})
		}
		return out, nil
	case output.LLMRoleSystem:
		return ticket.Message{
			Author:  ticket.AuthorSystem,
			Kind:    ticket.MessageKindProse,
			Message: msg.Content,
		}, nil
	default:
		return ticket.Message{
			Author:  ticket.AuthorAgent,
			Kind:    ticket.MessageKindProse,
			Message: msg.Content,
		}, nil
	}
}

// EncodeUserProse stores the user turn as typed prose (no JSON).
func EncodeUserProse(text string) (ticket.Message, error) {
	return encodeUserTurn(strings.TrimSpace(text))
}

func encodeUserTurn(text string) (ticket.Message, error) {
	if text == "" {
		return ticket.Message{
			Author:  ticket.AuthorUser,
			Kind:    ticket.MessageKindProse,
			Message: "",
		}, nil
	}
	return ticket.Message{
		Author:  ticket.AuthorUser,
		Kind:    ticket.MessageKindProse,
		Message: text,
	}, nil
}
