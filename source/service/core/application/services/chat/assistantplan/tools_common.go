package assistantplan

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

const maxHumanLen = 120

func runVirtual(ctx context.Context, call output.LLMToolCall, fn func(context.Context, json.RawMessage) (string, error)) (agentloopsvc.ToolOutput, error) {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	content, err := fn(ctx, args)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return agentloopsvc.ToolOutput{Content: naokihost.TruncateOutput(content)}, nil
}

// sessionRedirectOutput builds a tool result that carries a `session_redirect`
// card. The workbench parses this card off the tool_call_finished frame and
// navigates the user straight into the newly created interactive session
// (chat-as-ticket). Abort ends the turn so the redirect happens immediately.
// summary is a short human line kept for the transcript/logs.
func sessionRedirectOutput(projectID, trackerID, ticketID, name, summary string) agentloopsvc.ToolOutput {
	payload, _ := json.Marshal(map[string]string{
		"card":       "session_redirect",
		"project_id": projectID,
		"tracker_id": trackerID,
		"ticket_id":  ticketID,
		"name":       name,
		"summary":    summary,
	})
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}
}

func decodeArgs(raw json.RawMessage, dest any) error {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func toolFeedback(format string, args ...any) (string, error) {
	return fmt.Sprintf(format, args...), nil
}

func truncateHuman(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxHumanLen {
		return s
	}
	return s[:maxHumanLen-1] + "…"
}
