package listdir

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

func Run(ctx context.Context, env output.Environment, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}

	var cmd []string
	if a.Recursive {
		cmd = []string{"find", abs, "-printf", "%y\t%p\n"}
	} else {
		cmd = []string{"find", abs, "-maxdepth", "1", "-printf", "%y\t%p\n"}
	}
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, err
	}
	if res.ExitCode != 0 {
		return core.Feedback("%s %q: exit %d: %s", Name, abs, res.ExitCode, strings.TrimSpace(res.Stderr))
	}

	lines := strings.Split(strings.TrimRight(res.Stdout, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	if len(lines) > listDirCap {
		lines = append(lines[:listDirCap], fmt.Sprintf("... (%d more entries omitted)", len(lines)-listDirCap))
	}
	return core.Result{Content: joinLines(lines)}, nil
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	out := lines[0]
	for i := 1; i < len(lines); i++ {
		out += "\n" + lines[i]
	}
	return out
}
