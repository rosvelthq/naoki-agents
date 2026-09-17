package library

import (
	"encoding/json"
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// EncodeHint enriches typed persistence beyond the raw LLMMessage.
// NameByCallID / PreviewByCallID are filled by the agent turn (tool registry).
type EncodeHint struct {
	// HumanBody is the UI-safe tool_result body (status / ToHuman); empty → "ok".
	HumanBody string
	// NameByCallID maps tool_call_id → tool name (fills thr_messages.tool_name).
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

// DecodeMessage turns a persisted row into an LLM history message.
func DecodeMessage(m ticket.Message) (output.LLMMessage, bool) {
	kind := m.Kind
	if kind == "" {
		kind = ticket.MessageKindProse
	}
	raw := strings.TrimSpace(m.Message)
	if strings.HasPrefix(raw, "tool_calls:") {
		return output.LLMMessage{}, false
	}

	// Typed columns (post-normalize) win over any leftover JSON in message.
	switch kind {
	case ticket.MessageKindToolResult:
		callID := ""
		if m.ToolCallID != nil {
			callID = *m.ToolCallID
		}
		if callID == "" {
			return output.LLMMessage{}, false
		}
		return output.LLMMessage{
			Role:    output.LLMMessageRole("tool:" + callID),
			Content: m.RehydrateContent(),
		}, true
	case ticket.MessageKindAssistant:
		out := output.LLMMessage{Role: output.LLMRoleAssistant, Content: m.RehydrateContent()}
		for _, tc := range m.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, output.LLMToolCall{
				ID:               tc.ToolCallID,
				Name:             tc.Name,
				Arguments:        json.RawMessage(tc.Arguments),
				ThoughtSignature: tc.ThoughtSignature,
			})
		}
		return out, true
	}

	// TODO: remove JSON envelope decode — no prod rows; dead after typed kind columns.
	if env, ok := parseEnvelope(raw); ok {
		return decodeEnvelope(m, env)
	}

	content := m.RehydrateContent()
	if content == "" && raw != "" {
		content = raw
	}
	switch m.Author {
	case ticket.AuthorUser:
		return output.LLMMessage{Role: output.LLMRoleUser, Content: content}, true
	case ticket.AuthorSystem:
		// Legacy periodic "LOOP snapshot after turn N" markers — dropped from
		// model history (feature removed; rows may still exist in old threads).
		if strings.HasPrefix(strings.TrimSpace(content), "LOOP snapshot after turn") {
			return output.LLMMessage{}, false
		}
		return output.LLMMessage{Role: output.LLMRoleSystem, Content: content}, true
	default:
		return output.LLMMessage{Role: output.LLMRoleAssistant, Content: content}, true
	}
}

func decodeEnvelope(m ticket.Message, env MessageEnvelope) (output.LLMMessage, bool) {
	switch env.Kind {
	case KindToolResult:
		role := output.LLMMessageRole("tool:" + env.ToolCallID)
		return output.LLMMessage{Role: role, Content: env.Content}, true
	case KindAssistant:
		out := output.LLMMessage{Role: output.LLMRoleAssistant, Content: env.Text}
		for _, tc := range env.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, output.LLMToolCall{
				ID:               tc.ID,
				Name:             tc.Name,
				Arguments:        json.RawMessage(tc.Arguments),
				ThoughtSignature: tc.ThoughtSignature,
			})
		}
		return out, true
	case KindProse:
		switch m.Author {
		case ticket.AuthorUser:
			return output.LLMMessage{Role: output.LLMRoleUser, Content: env.Text}, true
		case ticket.AuthorSystem:
			return output.LLMMessage{Role: output.LLMRoleSystem, Content: env.Text}, true
		default:
			return output.LLMMessage{Role: output.LLMRoleAssistant, Content: env.Text}, true
		}
	}
	return output.LLMMessage{}, false
}

// TODO: remove with parseEnvelope/decodeEnvelope — JSON message envelopes are gone.
const (
	messageEnvelopeVersion = 1
	KindProse              = "prose"
	KindAssistant          = "assistant"
	KindToolResult         = "tool_result"
)

// TODO: remove MessageEnvelope and helpers — JSON message envelopes are gone.
type MessageEnvelope struct {
	V          int              `json:"v"`
	Kind       string           `json:"kind"`
	Text       string           `json:"text,omitempty"`
	ToolCalls  []ToolCallRecord `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	ToolName   string           `json:"tool_name,omitempty"`
	Content    string           `json:"content,omitempty"`
	Error      string           `json:"error,omitempty"`
}

type ToolCallRecord struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Arguments        string `json:"arguments,omitempty"`
	ThoughtSignature string `json:"thought_signature,omitempty"`
}

func parseEnvelope(raw string) (MessageEnvelope, bool) {
	if !strings.HasPrefix(raw, "{") {
		return MessageEnvelope{}, false
	}
	var env MessageEnvelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return MessageEnvelope{}, false
	}
	if env.V != messageEnvelopeVersion || env.Kind == "" {
		return MessageEnvelope{}, false
	}
	return env, true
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
