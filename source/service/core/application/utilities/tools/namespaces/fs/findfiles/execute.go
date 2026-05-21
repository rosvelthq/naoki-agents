package findfiles

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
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

	tmpDir, err := os.MkdirTemp("", "tool-findfiles-*")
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

	matches := make([]string, 0, findFilesCap+1)
	record := func(rel string) {
		matches = append(matches, path.Clean(path.Join(abs, filepath.ToSlash(rel))))
	}

	if !rootInfo.IsDir() {
		if globMatch(a.Pattern, filepath.Base(abs), filepath.Base(abs)) {
			matches = append(matches, abs)
		}
		return core.Result{Content: strings.Join(matches, "\n")}, nil
	}

	walkErr := filepath.WalkDir(hostRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == hostRoot {
			return nil
		}
		if len(matches) >= findFilesCap {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(hostRoot, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if globMatch(a.Pattern, d.Name(), relSlash) {
			record(rel)
		}
		return nil
	})
	if walkErr != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, walkErr)
	}

	if len(matches) > findFilesCap {
		matches = append(matches[:findFilesCap], fmt.Sprintf("... (%d more entries omitted)", len(matches)-findFilesCap))
	}
	return core.Result{Content: strings.Join(matches, "\n")}, nil
}

func globMatch(pattern, base, rel string) bool {
	if strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, rel)
		return ok
	}
	ok, _ := path.Match(pattern, base)
	return ok
}
