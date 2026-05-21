package gitdiff

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Ref string `json:"ref"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	cmd := []string{"git", "-C", core.WorkspacePath, "diff"}
	if a.Ref != "" {
		cmd = append(cmd, a.Ref)
	}
	res, err := rt.Exec(ctx, containerID, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	if res.ExitCode != 0 {
		return core.Feedback("%s: exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return core.Result{Content: res.Stdout}, nil
}
