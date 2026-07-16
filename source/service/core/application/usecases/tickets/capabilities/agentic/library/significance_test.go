package library

import (
	"testing"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func TestDeriveSignificance(t *testing.T) {
	cases := []struct {
		name string
		msg  output.LLMMessage
		want ticket.Significance
	}{
		{
			"final assistant reply",
			output.LLMMessage{Role: output.LLMRoleAssistant, Content: "done"},
			ticket.SignificanceTurn,
		},
		{
			"assistant tool round",
			output.LLMMessage{Role: output.LLMRoleAssistant, ToolCalls: []output.LLMToolCall{{Name: "naoki_get_ticket"}}},
			ticket.SignificanceLoop,
		},
		{
			"ask_user returns attention to the user",
			output.LLMMessage{Role: output.LLMRoleAssistant, ToolCalls: []output.LLMToolCall{{Name: "naoki_ask_user"}}},
			ticket.SignificanceTurn,
		},
		{
			"tool result",
			output.LLMMessage{Role: output.LLMMessageRole("tool:call-1"), Content: "{}"},
			ticket.SignificanceLoop,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveSignificance(tc.msg); got != tc.want {
				t.Fatalf("DeriveSignificance = %s, want %s", got, tc.want)
			}
		})
	}
}
