package library

import (
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const askUserToolName = "naoki_ask_user"

// DeriveSignificance classifies one agent-loop conversation append (D-09):
// TURN when attention returns to the user (final reply, ask_user), LOOP for
// intermediate work (tool rounds, tool results).
func DeriveSignificance(msg output.LLMMessage) ticket.Significance {
	if strings.HasPrefix(string(msg.Role), "tool:") {
		return ticket.SignificanceLoop
	}
	if msg.Role != output.LLMRoleAssistant {
		return ticket.SignificanceTurn
	}
	if len(msg.ToolCalls) == 0 {
		return ticket.SignificanceTurn
	}
	for _, tc := range msg.ToolCalls {
		if tc.Name == askUserToolName {
			return ticket.SignificanceTurn
		}
	}
	return ticket.SignificanceLoop
}
