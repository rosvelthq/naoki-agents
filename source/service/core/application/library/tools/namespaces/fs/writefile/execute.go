package writefile

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/gitpersist"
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
	if gitpersist.IsGitignorePath(abs) {
		before := ""
		if data, rerr := core.EnvReadFile(ctx, env, abs); rerr == nil {
			before = string(data)
		}
		if msg, ok := gitpersist.GateGitignoreWrite(before, a.Content, a.ConfirmProtected, a.Reason); !ok {
			return core.Feedback("%s: %s", Name, msg)
		}
	}
	if err := core.EnvWriteFile(ctx, env, abs, a.Content); err != nil {
		return core.Result{}, err
	}
	out, _ := json.Marshal(map[string]int{"bytes_written": len([]byte(a.Content))})
	return core.Result{Content: string(out)}, nil
}
