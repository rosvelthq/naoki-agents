package library

import (
	"encoding/json"
	"strings"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
)

func LLMToMessage(conversationID string, msg output.LLMMessage) chat.Message {
	role := chat.RoleUser
	var content []byte
	switch {
	case msg.Role == output.LLMRoleAssistant:
		role = chat.RoleAssistant
		calls := make([]chat.ToolCallContent, 0, len(msg.ToolCalls))
		for _, call := range msg.ToolCalls {
			calls = append(calls, chat.ToolCallContent{
				CallID:           call.ID,
				ToolName:         call.Name,
				Arguments:        call.Arguments,
				ThoughtSignature: call.ThoughtSignature,
			})
		}
		content, _ = json.Marshal(chat.AssistantContent{
			Text:             msg.Content,
			ReasoningContent: msg.ReasoningContent,
			ToolCalls:        calls,
		})
	case strings.HasPrefix(string(msg.Role), "tool:"):
		role = chat.RoleToolResult
		content, _ = json.Marshal(chat.ToolResultContent{
			CallID: strings.TrimPrefix(string(msg.Role), "tool:"),
			Output: msg.Content,
			Error:  nil,
		})
	default:
		content, _ = json.Marshal(chat.UserContent{Text: msg.Content})
	}
	return chat.Message{
		ConversationID: conversationID,
		Role:           role,
		Content:        content,
	}
}
