package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

// RunFunc executes a workspace-bound tool after the workspace is resolved.
type RunFunc func(ctx context.Context, env unit.Executor, args json.RawMessage) (Result, error)

// workspaceMissingHint is returned when no live workspace can be resolved.
// Keep this provider-agnostic: interactive sessions have their own prompt for
// naoki_enable_workspace; execution must not be steered toward that tool.
const workspaceMissingHint = "Pass a workspace from `available` (its exact name, repository full name, or repository name); omit it when only one is available."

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
		if len(names) == 1 {
			env.Workspace = names[0]
		} else {
			b, _ := json.Marshal(map[string]any{
				"ok":        false,
				"error":     fmt.Sprintf("%s: missing required workspace argument", toolName),
				"available": names,
				"hint":      workspaceMissingHint,
			})
			return agentloopsvc.ToolOutput{Content: string(b)}, nil
		}
	}
	resolvedName := resolveWorkspaceName(host, env.Workspace, names)
	environment, ok := host.ResolveWorkspace(resolvedName)
	if !ok {
		b, _ := json.Marshal(map[string]any{
			"ok":        false,
			"error":     fmt.Sprintf("%s: unknown workspace %q", toolName, env.Workspace),
			"available": names,
			"hint":      workspaceMissingHint,
		})
		return agentloopsvc.ToolOutput{Content: string(b)}, nil
	}
	ctx = WithWorkspaceTools(ctx, host.WorkspaceTools(resolvedName))
	res, err := run(ctx, environment, args)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return ToToolOutput(res), nil
}

func resolveWorkspaceName(host Host, requested string, names []string) string {
	if _, ok := host.ResolveWorkspace(requested); ok {
		return requested
	}
	sanitized := strings.ReplaceAll(strings.TrimSpace(requested), "/", "__")
	repo := sanitized
	if i := strings.LastIndex(repo, "__"); i >= 0 {
		repo = repo[i+2:]
	}
	var matches []string
	for _, name := range names {
		nameRepo := name
		if i := strings.LastIndex(nameRepo, "__"); i >= 0 {
			nameRepo = nameRepo[i+2:]
		}
		if name == sanitized || nameRepo == repo || strings.HasSuffix(name, "__"+repo) {
			matches = append(matches, name)
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return requested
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
