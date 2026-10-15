package readfile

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
	Path   string   `json:"path"`
	Paths  []string `json:"paths"`
	Offset *int     `json:"offset"`
	Limit  *int     `json:"limit"`
}

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a runArgs
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	paths := append([]string{}, a.Paths...)
	if a.Path != "" {
		if len(paths) > 0 {
			return core.Feedback("%s: use path or paths, not both", Name)
		}
		paths = []string{a.Path}
	}
	if len(paths) == 0 {
		return core.Feedback("%s: path is required", Name)
	}
	if len(paths) > 10 {
		return core.Feedback("%s: paths maximum is 10", Name)
	}
	absPaths := make([]string, 0, len(paths))
	for _, path := range paths {
		abs, err := core.ResolveWorkspacePath(path)
		if err != nil {
			return core.Feedback("%v", err)
		}
		absPaths = append(absPaths, abs)
	}
	if runner := core.WorkspaceToolsFrom(ctx); runner != nil {
		payload := map[string]any{"root": core.WorkspacePath, "reader": core.ReaderFrom(ctx)}
		if len(absPaths) == 1 {
			payload["path"] = absPaths[0]
		} else {
			payload["paths"] = absPaths
		}
		if a.Offset != nil {
			payload["offset"] = *a.Offset
		}
		if a.Limit != nil {
			payload["limit"] = *a.Limit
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
	abs := absPaths[0]
	size, err := core.EnvPathBytes(ctx, env, abs)
	if err != nil {
		return core.Feedback("%s %q: size check failed: %v", Name, abs, err)
	}
	if size > int64(core.MaxResultBytes) {
		return core.Feedback("%s %q: file exceeds %d byte limit (%d bytes)", Name, abs, core.MaxResultBytes, size)
	}
	data, err := core.EnvReadFile(ctx, env, abs)
	if err != nil {
		return core.Result{}, err
	}
	if int64(len(data)) > int64(core.MaxResultBytes) {
		return core.Feedback("%s %q: file exceeds %d byte limit (%d bytes)", Name, abs, core.MaxResultBytes, len(data))
	}
	return core.Result{Content: string(data)}, nil
}
