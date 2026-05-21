package writefile

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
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
	tmpDir, err := os.MkdirTemp("", "tool-writefile-*")
	if err != nil {
		return core.Result{}, fmt.Errorf("%s %q: create temp dir: %w", Name, abs, err)
	}
	defer os.RemoveAll(tmpDir)

	hostPath := filepath.Join(tmpDir, "content.tmp")
	if err := os.WriteFile(hostPath, []byte(a.Content), 0o644); err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}
	if err := rt.CopyTo(ctx, containerID, hostPath, abs); err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}
	out, _ := json.Marshal(map[string]int{"bytes_written": len([]byte(a.Content))})
	return core.Result{Content: string(out)}, nil
}
