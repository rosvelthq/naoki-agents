package writefile

import (
	"context"
	"encoding/json"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env output.Environment, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}
	if err := core.EnvWriteFile(ctx, env, abs, a.Content); err != nil {
		return core.Result{}, err
	}
	out, _ := json.Marshal(map[string]int{"bytes_written": len([]byte(a.Content))})
	return core.Result{Content: string(out)}, nil
}
