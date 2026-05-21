package readfile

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
		Path string `json:"path"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}
	size, err := core.ContainerPathBytes(ctx, rt, containerID, abs)
	if err != nil {
		return core.Feedback("%s %q: size check failed: %v", Name, abs, err)
	}
	if size > int64(core.MaxResultBytes) {
		return core.Feedback("%s %q: file exceeds %d byte limit (%d bytes)", Name, abs, core.MaxResultBytes, size)
	}
	tmpDir, err := os.MkdirTemp("", "tool-readfile-*")
	if err != nil {
		return core.Result{}, fmt.Errorf("%s %q: create temp dir: %w", Name, abs, err)
	}
	defer os.RemoveAll(tmpDir)

	hostPath := filepath.Join(tmpDir, filepath.Base(abs))
	if err := rt.CopyFrom(ctx, containerID, abs, hostPath); err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}
	data, err := os.ReadFile(hostPath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}
	if int64(len(data)) > int64(core.MaxResultBytes) {
		return core.Feedback("%s %q: file exceeds %d byte limit (%d bytes)", Name, abs, core.MaxResultBytes, len(data))
	}
	return core.Result{Content: string(data)}, nil
}
