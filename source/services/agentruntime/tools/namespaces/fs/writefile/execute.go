package writefile

import (
	"context"
	"encoding/json"

	"naokiagents/platform/llm"
	agentloopsvc "naokiagents/services/agentruntime"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/unit"
)

func (t *Tool) Execute(ctx context.Context, call llm.ToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, t.run)
}

func (t *Tool) run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	return run(ctx, env, raw, t.guard)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	return run(ctx, env, raw, nil)
}

func run(ctx context.Context, env unit.Executor, raw json.RawMessage, guard WriteGuard) (core.Result, error) {
	var a struct {
		Path             string `json:"path"`
		Content          string `json:"content"`
		ConfirmProtected bool   `json:"confirm_protected"`
		Reason           string `json:"reason"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}
	if guard != nil && guard.Protects(abs) {
		before := ""
		if data, rerr := core.EnvReadFile(ctx, env, abs); rerr == nil {
			before = string(data)
		}
		if msg, ok := guard.Check(abs, before, a.Content, a.ConfirmProtected, a.Reason); !ok {
			return core.Feedback("%s: %s", Name, msg)
		}
	}
	if err := core.EnvWriteFile(ctx, env, abs, a.Content); err != nil {
		return core.Result{}, err
	}
	out, _ := json.Marshal(map[string]int{"bytes_written": len([]byte(a.Content))})
	return core.Result{Content: string(out)}, nil
}
