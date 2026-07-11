package library

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const messageEnvelopeVersion = 1

// Message kinds stored in tkt_messages.message (JSON). Plain text remains valid
// for legacy rows and is treated as prose.
const (
	KindProse      = "prose"
	KindAssistant  = "assistant"
	KindToolResult = "tool_result"
)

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
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments,omitempty"`
}

// EncodeLLMMessage persists one agent-loop conversation append for UI + rehydrate.
func EncodeLLMMessage(msg output.LLMMessage) (ticket.Author, string, error) {
	role := string(msg.Role)
	if strings.HasPrefix(role, "tool:") {
		callID := strings.TrimPrefix(role, "tool:")
		env := MessageEnvelope{
			V:          messageEnvelopeVersion,
			Kind:       KindToolResult,
			ToolCallID: callID,
			Content:    msg.Content,
		}
		b, err := json.Marshal(env)
		if err != nil {
			return "", "", err
		}
		return ticket.AuthorSystem, string(b), nil
	}
	switch msg.Role {
	case output.LLMRoleUser:
		env := MessageEnvelope{V: messageEnvelopeVersion, Kind: KindProse, Text: msg.Content}
		b, err := json.Marshal(env)
		if err != nil {
			return "", "", err
		}
		return ticket.AuthorUser, string(b), nil
	case output.LLMRoleAssistant:
		env := MessageEnvelope{V: messageEnvelopeVersion, Kind: KindAssistant, Text: msg.Content}
		for _, tc := range msg.ToolCalls {
			env.ToolCalls = append(env.ToolCalls, ToolCallRecord{
				ID:        tc.ID,
				Name:      tc.Name,
				Arguments: string(tc.Arguments),
			})
		}
		b, err := json.Marshal(env)
		if err != nil {
			return "", "", err
		}
		return ticket.AuthorAgent, string(b), nil
	case output.LLMRoleSystem:
		env := MessageEnvelope{V: messageEnvelopeVersion, Kind: KindProse, Text: msg.Content}
		b, err := json.Marshal(env)
		if err != nil {
			return "", "", err
		}
		return ticket.AuthorSystem, string(b), nil
	default:
		return ticket.AuthorAgent, msg.Content, nil
	}
}

// DecodeMessage turns a persisted row into an LLM history message.
func DecodeMessage(m ticket.Message) (output.LLMMessage, bool) {
	raw := strings.TrimSpace(m.Message)
	if raw == "" {
		return output.LLMMessage{}, false
	}
	if env, ok := parseEnvelope(raw); ok {
		switch env.Kind {
		case KindToolResult:
			role := output.LLMMessageRole("tool:" + env.ToolCallID)
			return output.LLMMessage{Role: role, Content: env.Content}, true
		case KindAssistant:
			out := output.LLMMessage{Role: output.LLMRoleAssistant, Content: env.Text}
			for _, tc := range env.ToolCalls {
				out.ToolCalls = append(out.ToolCalls, output.LLMToolCall{
					ID:        tc.ID,
					Name:      tc.Name,
					Arguments: json.RawMessage(tc.Arguments),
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
	}
	// Legacy plain text / tool_calls:N stubs.
	if strings.HasPrefix(raw, "tool_calls:") {
		return output.LLMMessage{}, false
	}
	switch m.Author {
	case ticket.AuthorUser:
		return output.LLMMessage{Role: output.LLMRoleUser, Content: raw}, true
	case ticket.AuthorSystem:
		return output.LLMMessage{Role: output.LLMRoleSystem, Content: raw}, true
	default:
		return output.LLMMessage{Role: output.LLMRoleAssistant, Content: raw}, true
	}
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

// ParseEnvelopeForUI exposes envelope parsing for handlers/tests.
func ParseEnvelopeForUI(raw string) (MessageEnvelope, bool) {
	return parseEnvelope(raw)
}

// EncodeUserProse stores the user turn the same way as loop appends.
func EncodeUserProse(text string) (string, error) {
	env := MessageEnvelope{V: messageEnvelopeVersion, Kind: KindProse, Text: text}
	b, err := json.Marshal(env)
	if err != nil {
		return "", fmt.Errorf("encode user prose: %w", err)
	}
	return string(b), nil
}
