package library

import (
	"context"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

type submitEvaluationTool struct {
	expectedTickets []string
}

// SubmitEvaluationTool returns the terminal tool that validates and accepts
// the structured evaluation JSON from the agent loop.
func SubmitEvaluationTool(expectedTickets []string) agentloopsvc.Tool {
	cp := make([]string, len(expectedTickets))
	copy(cp, expectedTickets)
	return &submitEvaluationTool{expectedTickets: cp}
}

func (*submitEvaluationTool) Schema() output.ToolSchema {
	return SubmitEvaluationSchema()
}

func (*submitEvaluationTool) ToHumanString(_ output.LLMToolCall) string {
	return submitEvaluationToolName
}

func (t *submitEvaluationTool) Execute(_ context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	body := strings.TrimSpace(string(call.Arguments))
	if body == "" || body == "null" {
		body = "{}"
	}
	if _, err := ParseEvaluation(body, t.expectedTickets); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("invalid evaluation payload: %v", err)}, nil
	}
	return agentloopsvc.ToolOutput{
		Content:    body,
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}
