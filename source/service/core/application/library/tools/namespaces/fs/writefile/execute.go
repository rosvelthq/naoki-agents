package writefile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

type runArgs struct {
	Path             string `json:"path"`
	Content          string `json:"content"`
	ConfirmProtected bool   `json:"confirm_protected"`
	Reason           string `json:"reason"`
}

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a runArgs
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
	if runner := core.WorkspaceToolsFrom(ctx); runner != nil {
		body, _ := json.Marshal(map[string]any{
			"root": core.WorkspacePath, "reader": core.ReaderFrom(ctx), "path": abs, "content": a.Content,
		})
		res, runErr := runner.RunTool(ctx, Name, body)
		switch {
		case runErr == nil && res.OK:
			return core.Result{Content: res.Content}, nil
		case runErr == nil && !res.OK:
			return core.Feedback("%s: %s", Name, strings.TrimSpace(res.Error))
		case errors.Is(runErr, unit.ErrToolUnsupported):
		case runErr != nil:
			return core.Result{}, fmt.Errorf("%s pod tool: %w", Name, runErr)
		}
	}
	// Older pods fall back to exec and cannot enforce the native stale-write guard.
	if err := core.EnvWriteFile(ctx, env, abs, a.Content); err != nil {
		return core.Result{}, err
	}
	out, _ := json.Marshal(map[string]int{"bytes_written": len([]byte(a.Content))})
	return core.Result{Content: string(out)}, nil
}
