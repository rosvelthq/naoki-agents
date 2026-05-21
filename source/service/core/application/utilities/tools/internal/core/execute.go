package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// RunFunc executes a workspace-bound tool after the workspace is resolved.
type RunFunc func(ctx context.Context, rt output.ContainerRuntime, containerID string, args json.RawMessage) (Result, error)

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
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: missing required `workspace` argument; available: %s",
			toolName, strings.Join(names, ", "))}, nil
	}
	containerID, ok := host.ResolveWorkspace(env.Workspace)
	if !ok {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("%s: unknown workspace %q; available: %s",
			toolName, env.Workspace, strings.Join(names, ", "))}, nil
	}
	res, err := run(ctx, host.Runtime(), containerID, args)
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
	res, err := run(ctx, nil, "", args)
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
