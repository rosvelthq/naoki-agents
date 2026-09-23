package readfile

import (
	"context"
	"encoding/json"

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
		Path string `json:"path"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}
	size, err := core.EnvPathBytes(ctx, env, abs)
	if err != nil {
		return core.Feedback("%s %q: size check failed: %v", Name, abs, err)
	}
	if size > int64(core.MaxResultBytes) {
		return core.Feedback("%s %q: file exceeds %d byte limit (%d bytes)", Name, abs, core.MaxResultBytes, size)
	}
	data, err := core.EnvReadFile(ctx, env, abs)
	if err != nil {
		return core.Result{}, err
	}
	if int64(len(data)) > int64(core.MaxResultBytes) {
		return core.Feedback("%s %q: file exceeds %d byte limit (%d bytes)", Name, abs, core.MaxResultBytes, len(data))
	}
	return core.Result{Content: string(data)}, nil
}
