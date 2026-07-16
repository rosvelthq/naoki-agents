package askuser

import (
	"strings"

	"naokiagents/service/core/domain/ticket"
)

// PendingAskUser is an assistant tool call waiting for a HITL tool_result.
type PendingAskUser struct {
	ToolCallID      string
	AgentID         string
	ParentMessageID string
	AskMessageID    string
}

// FindPendingAskUser returns the newest unanswered naoki_ask_user call.
func FindPendingAskUser(rows []ticket.Message) (PendingAskUser, bool) {
	answered := make(map[string]struct{})
	for _, m := range rows {
		if m.Kind == ticket.MessageKindToolResult && m.ToolCallID != nil {
			answered[strings.TrimSpace(*m.ToolCallID)] = struct{}{}
		}
	}
	var pending PendingAskUser
	found := false
	for _, m := range rows {
		if m.Kind != ticket.MessageKindAssistant {
			continue
		}
		for _, tc := range m.ToolCalls {
			if tc.Name != ToolName {
				continue
			}
			id := strings.TrimSpace(tc.ToolCallID)
			if id == "" {
				continue
			}
			if _, ok := answered[id]; ok {
				continue
			}
			parent := ""
			if m.ParentMessageID != nil {
				parent = strings.TrimSpace(*m.ParentMessageID)
			}
			agentID := ""
			if m.AgentID != nil {
				agentID = *m.AgentID
			}
			pending = PendingAskUser{
				ToolCallID: id, AgentID: agentID,
				ParentMessageID: parent, AskMessageID: m.ID,
			}
			found = true
		}
	}
	return pending, found
}
