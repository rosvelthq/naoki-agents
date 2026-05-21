package listdir

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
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
	tmpDir, err := os.MkdirTemp("", "tool-listdir-*")
	if err != nil {
		return core.Result{}, fmt.Errorf("%s %q: create temp dir: %w", Name, abs, err)
	}
	defer os.RemoveAll(tmpDir)

	hostRoot := filepath.Join(tmpDir, "root")
	if err := rt.CopyFrom(ctx, containerID, abs, hostRoot); err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}

	rootInfo, err := os.Stat(hostRoot)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}
	lines := make([]string, 0, listDirCap+1)
	lines = append(lines, formatListEntry(rootInfo.IsDir(), abs))

	if rootInfo.IsDir() {
		if a.Recursive {
			err = filepath.WalkDir(hostRoot, func(p string, d os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if p == hostRoot {
					return nil
				}
				rel, err := filepath.Rel(hostRoot, p)
				if err != nil {
					return err
				}
				containerPath := path.Join(abs, filepath.ToSlash(rel))
				lines = append(lines, formatListEntry(d.IsDir(), containerPath))
				return nil
			})
			if err != nil {
				return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
			}
		} else {
			entries, err := os.ReadDir(hostRoot)
			if err != nil {
				return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
			}
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
			for _, entry := range entries {
				lines = append(lines, formatListEntry(entry.IsDir(), path.Join(abs, entry.Name())))
			}
		}
	}

	if len(lines) > listDirCap {
		lines = append(lines[:listDirCap], fmt.Sprintf("... (%d more entries omitted)", len(lines)-listDirCap))
	}
	return core.Result{Content: joinLines(lines)}, nil
}

func formatListEntry(isDir bool, p string) string {
	kind := "f"
	if isDir {
		kind = "d"
	}
	return kind + "\t" + p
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
