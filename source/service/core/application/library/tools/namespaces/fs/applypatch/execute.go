package applypatch

import (
	"context"
	"encoding/json"
	"path"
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
		Diff string `json:"diff"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Diff) == "" {
		return core.Feedback("%s: empty diff", Name)
	}

	patchPath := path.Join(core.WorkspacePath, ".naoki_apply.patch")
	if err := core.EnvWriteTemp(ctx, env, patchPath, a.Diff); err != nil {
		return core.Result{}, err
	}

	res, err := env.Exec(ctx,
		[]string{"git", "-C", core.WorkspacePath, "apply", "--", patchPath},
		core.WorkspacePath)
	if err != nil {
		return core.Result{}, err
	}
	if res.ExitCode != 0 {
		return core.Feedback("%s: exit %d\nstdout:\n%s\nstderr:\n%s",
			Name, res.ExitCode, strings.TrimSpace(res.Stdout), strings.TrimSpace(res.Stderr))
	}
	changed := countPatchedFiles(a.Diff)
	out, _ := json.Marshal(map[string]int{"files_changed": changed})
	return core.Result{Content: string(out)}, nil
}

func countPatchedFiles(s string) int {
	seen := map[string]struct{}{}
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "+++ b/") {
			continue
		}
		name := strings.TrimPrefix(line, "+++ b/")
		if name == "" || name == "/dev/null" {
			continue
		}
		seen[name] = struct{}{}
	}
	return len(seen)
}
