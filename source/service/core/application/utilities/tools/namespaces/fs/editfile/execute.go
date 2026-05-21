package editfile

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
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
		Path                string `json:"path"`
		OldText             string `json:"old_text"`
		NewText             string `json:"new_text"`
		ReplaceAll          bool   `json:"replace_all"`
		ExpectedOccurrences int    `json:"expected_occurrences"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.OldText == "" {
		return core.Feedback("%s: old_text cannot be empty", Name)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}

	tmpDir, err := os.MkdirTemp("", "tool-editfile-*")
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

	content := string(data)
	matches := strings.Count(content, a.OldText)
	if matches == 0 {
		return core.Feedback("%s: old_text not found in %s", Name, a.Path)
	}
	if a.ExpectedOccurrences > 0 && matches != a.ExpectedOccurrences {
		return core.Feedback("%s: expected %d occurrences, found %d", Name, a.ExpectedOccurrences, matches)
	}
	if !a.ReplaceAll && a.ExpectedOccurrences == 0 && matches > 1 {
		return core.Feedback("%s: matched %d occurrences; pass expected_occurrences or set replace_all=true", Name, matches)
	}

	replacements := 1
	updated := strings.Replace(content, a.OldText, a.NewText, 1)
	if a.ReplaceAll {
		replacements = matches
		updated = strings.ReplaceAll(content, a.OldText, a.NewText)
	}

	if err := os.WriteFile(hostPath, []byte(updated), 0o644); err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}
	if err := rt.CopyTo(ctx, containerID, hostPath, abs); err != nil {
		return core.Result{}, fmt.Errorf("%s %q: %w", Name, abs, err)
	}

	out, _ := json.Marshal(map[string]int{"replacements": replacements, "matches_found": matches})
	return core.Result{Content: string(out)}, nil
}
