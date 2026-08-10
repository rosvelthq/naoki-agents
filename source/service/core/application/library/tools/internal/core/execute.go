package core

import (
	"context"
	"encoding/json"
	"fmt"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// RunFunc executes a workspace-bound tool after the workspace is resolved.
type RunFunc func(ctx context.Context, env output.Environment, args json.RawMessage) (Result, error)

// workspaceMissingHint is returned when no live workspace can be resolved.
// It must not push planning sessions into naoki_enable_workspace — that boot
// costs minutes and is only for turns that need code or a preview.
const workspaceMissingHint = "Pass a workspace name from available. If available is empty, there is no live environment yet — for sessions, call naoki_enable_workspace only when the user asked for code or a preview (not while planning), then use a name from its result."

func ExecuteWorkspace(ctx context.Context, host Host, toolName string, call output.LLMToolCall, run RunFunc) (agentloopsvc.ToolOutput, error) {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var env struct {
		Workspace string `json:"workspace"`
	}
	if err := json.Unmarshal(args, &env); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
	}
	names := host.WorkspaceNames()
	if env.Workspace == "" {
		b, _ := json.Marshal(map[string]any{
			"ok":        false,
			"error":     fmt.Sprintf("%s: missing required workspace argument", toolName),
			"available": names,
			"hint":      workspaceMissingHint,
		})
		return agentloopsvc.ToolOutput{Content: string(b)}, nil
	}
	environment, ok := host.ResolveWorkspace(env.Workspace)
	if !ok {
		b, _ := json.Marshal(map[string]any{
			"ok":        false,
			"error":     fmt.Sprintf("%s: unknown workspace %q", toolName, env.Workspace),
			"available": names,
			"hint":      workspaceMissingHint,
		})
		return agentloopsvc.ToolOutput{Content: string(b)}, nil
	}
	res, err := run(ctx, environment, args)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return ToToolOutput(res), nil
}

func ExecuteVirtual(ctx context.Context, call output.LLMToolCall, run RunFunc) (agentloopsvc.ToolOutput, error) {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	res, err := run(ctx, nil, args)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return ToToolOutput(res), nil
}

// ToToolOutput maps a tool result into the agent-loop output shape.
func ToToolOutput(res Result) agentloopsvc.ToolOutput {
	return agentloopsvc.ToolOutput{
		Content:    TruncateContent(res.Content),
		Abort:      res.Abort,
		StopReason: agentloopsvc.StopReason(res.Stop),
	}
}
