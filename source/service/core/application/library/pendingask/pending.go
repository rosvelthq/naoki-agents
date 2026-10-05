// Package pendingask finds the newest interactive call waiting for an answer.
package pendingask

import (
	"strings"

	"naokiagents/services/conversations"
)

// Ask is an assistant tool call waiting for an answer.
type Ask struct {
	ToolCallID      string
	AgentID         string
	ParentMessageID string
	MessageID       string
	Interaction     *conversations.Interaction
}

// Find returns the newest unanswered interactive call. Only the newest
// assistant row containing an interaction counts: an older ask is superseded
// by a newer one.
//
// Tool results match the nearest preceding assistant call with the same id;
// providers may reuse ids in one thread. In an ASSISTANT thread the answer is
// a user message rather than a tool result, so a newer user row closes the ask.
func Find(rows []conversations.Message, typ conversations.ThreadType) (Ask, bool) {
	unmatched := map[string]int{}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		switch row.Type {
		case conversations.TypeUser:
			if typ == conversations.ThreadAssistant {
				return Ask{}, false
			}
		case conversations.TypeToolResult:
			if row.ToolCallID != nil {
				if id := strings.TrimSpace(*row.ToolCallID); id != "" {
					unmatched[id]++
				}
			}
		case conversations.TypeAssistant:
			var view conversations.AssistantView
			if err := row.Payload.DecodeView(&view); err != nil {
				continue
			}
			asks := false
			for _, call := range view.Calls {
				if call.Interaction == nil {
					continue
				}
				asks = true
				if unmatched[call.ID] != 0 {
					continue
				}
				ask := Ask{ToolCallID: call.ID, MessageID: row.ID, Interaction: call.Interaction}
				if row.AgentID != nil {
					ask.AgentID = strings.TrimSpace(*row.AgentID)
				}
				if row.ParentMessageID != nil {
					ask.ParentMessageID = strings.TrimSpace(*row.ParentMessageID)
				}
				return ask, true
			}
			if asks {
				return Ask{}, false
			}
			for _, call := range view.Calls {
				if unmatched[call.ID] > 0 {
					unmatched[call.ID]--
				}
			}
		}
	}
	return Ask{}, false
}
