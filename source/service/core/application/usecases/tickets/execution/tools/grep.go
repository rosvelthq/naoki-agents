package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

func init() {
	register("grep", grep)
}

type grepArgs struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
	Glob    string `json:"glob"`
}

func grep(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a grepArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	if a.Pattern == "" {
		return feedback("grep: empty pattern")
	}
	scope := WorkspacePath
	if a.Path != "" {
		abs, err := resolveWorkspacePath(a.Path)
		if err != nil {
			return feedback("%v", err)
		}
		scope = abs
	}
	cmd := []string{"rg", "--no-heading", "--line-number", "--color=never"}
	if a.Glob != "" {
		cmd = append(cmd, "--glob", a.Glob)
	}
	cmd = append(cmd, "--", a.Pattern, scope)
	res, err := rt.Exec(ctx, containerID, cmd, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("grep: %w", err)
	}
	// rg exits 1 on "no matches" — surface as empty result, not error.
	if res.ExitCode == 1 && strings.TrimSpace(res.Stderr) == "" {
		return Result{Content: ""}, nil
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return feedback("grep: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return Result{Content: res.Stdout}, nil
}
