package editfile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

type editSpec struct {
	OldText    string `json:"old_text"`
	NewText    string `json:"new_text"`
	ReplaceAll bool   `json:"replace_all"`
}

type runArgs struct {
	Path                string     `json:"path"`
	OldText             string     `json:"old_text"`
	NewText             string     `json:"new_text"`
	ReplaceAll          bool       `json:"replace_all"`
	ExpectedOccurrences int        `json:"expected_occurrences"`
	Edits               []editSpec `json:"edits"`
	ConfirmProtected    bool       `json:"confirm_protected"`
	Reason              string     `json:"reason"`
}

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a runArgs
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.OldText == "" && len(a.Edits) == 0 {
		return core.Feedback("%s: old_text cannot be empty", Name)
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}

	edits := a.Edits
	if len(edits) == 0 {
		edits = []editSpec{{OldText: a.OldText, NewText: a.NewText, ReplaceAll: a.ReplaceAll}}
	}
	var content, updated string
	if gitpersist.IsGitignorePath(abs) {
		data, readErr := core.EnvReadFile(ctx, env, abs)
		if readErr != nil {
			return core.Result{}, readErr
		}
		content = string(data)
		var applyErr error
		updated, _, applyErr = applyEdits(content, edits, a.ExpectedOccurrences, len(a.Edits) == 0)
		if applyErr != nil {
			return core.Feedback("%s: %v", Name, applyErr)
		}
		if msg, ok := gitpersist.GateGitignoreWrite(content, updated, a.ConfirmProtected, a.Reason); !ok {
			return core.Feedback("%s: %s", Name, msg)
		}
	}
	if runner := core.WorkspaceToolsFrom(ctx); runner != nil {
		payload := map[string]any{"root": core.WorkspacePath, "reader": core.ReaderFrom(ctx), "path": abs}
		if len(a.Edits) > 0 {
			payload["edits"] = a.Edits
		} else {
			payload["old_text"] = a.OldText
			payload["new_text"] = a.NewText
			payload["replace_all"] = a.ReplaceAll
			if a.ExpectedOccurrences > 0 {
				payload["expected_occurrences"] = a.ExpectedOccurrences
			}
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
	// Older pods fall back to exec and cannot enforce the native stale-write guard.
	if content == "" && updated == "" {
		data, readErr := core.EnvReadFile(ctx, env, abs)
		if readErr != nil {
			return core.Result{}, readErr
		}
		content = string(data)
	}
	updated, replacements, err := applyEdits(content, edits, a.ExpectedOccurrences, len(a.Edits) == 0)
	if err != nil {
		return core.Feedback("%s: %v", Name, err)
	}

	if err := core.EnvWriteFile(ctx, env, abs, updated); err != nil {
		return core.Result{}, err
	}

	out, _ := json.Marshal(map[string]int{"replacements": replacements, "matches_found": replacements})
	return core.Result{Content: string(out)}, nil
}

func applyEdits(content string, edits []editSpec, expected int, single bool) (string, int, error) {
	updated := content
	total := 0
	for _, edit := range edits {
		if edit.OldText == "" {
			return "", 0, fmt.Errorf("old_text cannot be empty")
		}
		matches := strings.Count(updated, edit.OldText)
		if matches == 0 {
			return "", 0, fmt.Errorf("old_text not found")
		}
		if single && expected > 0 && matches != expected {
			return "", 0, fmt.Errorf("expected %d occurrences, found %d", expected, matches)
		}
		if !edit.ReplaceAll && ((!single && matches > 1) || (single && expected == 0 && matches > 1)) {
			return "", 0, fmt.Errorf("matched %d occurrences; pass expected_occurrences or set replace_all=true", matches)
		}
		n := 1
		if edit.ReplaceAll {
			n = matches
		}
		updated = strings.Replace(updated, edit.OldText, edit.NewText, n)
		total += n
	}
	return updated, total, nil
}
