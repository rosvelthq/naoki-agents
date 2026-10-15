package findfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

type runArgs struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
	Limit   *int   `json:"limit"`
	Offset  int    `json:"offset"`
	Sort    string `json:"sort"`
}

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a runArgs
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
	if runner := core.WorkspaceToolsFrom(ctx); runner != nil {
		payload := map[string]any{
			"root": core.WorkspacePath, "pattern": a.Pattern, "offset": a.Offset,
		}
		if strings.TrimSpace(a.Path) != "" {
			payload["path"] = abs
		}
		if a.Limit != nil {
			payload["limit"] = *a.Limit
		}
		if a.Sort != "" {
			payload["sort"] = a.Sort
		}
		body, _ := json.Marshal(payload)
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
