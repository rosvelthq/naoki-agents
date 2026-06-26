package assistantreads

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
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
