package applypatch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Diff string `json:"diff"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Diff) == "" {
		return core.Feedback("%s: empty diff", Name)
	}
	tmpFile, err := os.CreateTemp("", "tool-applypatch-*.diff")
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: create temp file: %w", Name, err)
	}
	hostPath := tmpFile.Name()
	if _, err := tmpFile.WriteString(a.Diff); err != nil {
		tmpFile.Close()
		_ = os.Remove(hostPath)
		return core.Result{}, fmt.Errorf("%s: write temp file: %w", Name, err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(hostPath)
		return core.Result{}, fmt.Errorf("%s: close temp file: %w", Name, err)
	}
	defer os.Remove(hostPath)

	containerPatchPath := path.Join(core.WorkspacePath, ".naoki_apply.patch")
	if err := rt.CopyTo(ctx, containerID, hostPath, containerPatchPath); err != nil {
		return core.Result{}, fmt.Errorf("%s: copy patch: %w", Name, err)
	}

	res, err := rt.Exec(ctx, containerID,
		[]string{"git", "-C", core.WorkspacePath, "apply", "--", containerPatchPath},
		core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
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
