package gitlog

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Count    int    `json:"count"`
		Oneline  bool   `json:"oneline"`
		Ref      string `json:"ref"`
		FilePath string `json:"file_path"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}

	count := a.Count
	if count <= 0 {
		count = defaultCommits
	}
	if count > maxCommits {
		count = maxCommits
	}

	cmd := []string{"git", "-C", core.WorkspacePath, "log", "-n", strconv.Itoa(count)}
	if a.Oneline {
		cmd = append(cmd, "--oneline")
	}
	if strings.TrimSpace(a.Ref) != "" {
		cmd = append(cmd, a.Ref)
	}
	if strings.TrimSpace(a.FilePath) != "" {
		pathArg, err := core.ResolveWorkspacePath(a.FilePath)
		if err != nil {
			return core.Feedback("%v", err)
		}
		cmd = append(cmd, "--", pathArg)
	}

	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	if res.ExitCode != 0 {
		return core.Feedback("%s: exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return core.Result{Content: res.Stdout}, nil
}
