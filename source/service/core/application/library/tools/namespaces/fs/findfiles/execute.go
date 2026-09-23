package findfiles

import (
	"context"
	"encoding/json"
	"fmt"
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
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Pattern) == "" {
		return core.Feedback("%s: empty pattern", Name)
	}

	scope := "."
	if strings.TrimSpace(a.Path) != "" {
		scope = a.Path
	}
	abs, err := core.ResolveWorkspacePath(scope)
	if err != nil {
		return core.Feedback("%v", err)
	}

	cmd := []string{"find", abs, "-name", a.Pattern}
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, err
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return core.Feedback("%s %q: exit %d: %s", Name, abs, res.ExitCode, strings.TrimSpace(res.Stderr))
	}

	matches := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	if len(matches) == 1 && matches[0] == "" {
		matches = nil
	}
	if len(matches) > findFilesCap {
		matches = append(matches[:findFilesCap], fmt.Sprintf("... (%d more entries omitted)", len(matches)-findFilesCap))
	}
	return core.Result{Content: strings.Join(matches, "\n")}, nil
}
