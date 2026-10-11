package editfile

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/platform/llm"
	agentloopsvc "naokiagents/services/agentruntime"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/unit"
)

func (t *Tool) Execute(ctx context.Context, call llm.ToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, t.run)
}

func (t *Tool) run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	return run(ctx, env, raw, t.guard)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	return run(ctx, env, raw, nil)
}

func run(ctx context.Context, env unit.Executor, raw json.RawMessage, guard WriteGuard) (core.Result, error) {
	var a struct {
		Path                string `json:"path"`
		OldText             string `json:"old_text"`
		NewText             string `json:"new_text"`
		ReplaceAll          bool   `json:"replace_all"`
		ExpectedOccurrences int    `json:"expected_occurrences"`
		ConfirmProtected    bool   `json:"confirm_protected"`
		Reason              string `json:"reason"`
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

	data, err := core.EnvReadFile(ctx, env, abs)
	if err != nil {
		return core.Result{}, err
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

	if guard != nil && guard.Protects(abs) {
		if msg, ok := guard.Check(abs, content, updated, a.ConfirmProtected, a.Reason); !ok {
			return core.Feedback("%s: %s", Name, msg)
		}
	}

	if err := core.EnvWriteFile(ctx, env, abs, updated); err != nil {
		return core.Result{}, err
	}

	out, _ := json.Marshal(map[string]int{"replacements": replacements, "matches_found": matches})
	return core.Result{Content: string(out)}, nil
}
