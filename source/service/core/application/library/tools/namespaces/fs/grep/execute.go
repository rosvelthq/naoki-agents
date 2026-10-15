package grep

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

const grepFallbackMaxScopeBytes = 32 << 20 // 32 MiB

type runArgs struct {
	Pattern    string   `json:"pattern"`
	Patterns   []string `json:"patterns"`
	Path       string   `json:"path"`
	Literal    bool     `json:"literal"`
	IgnoreCase *bool    `json:"ignore_case"`
	Mode       string   `json:"mode"`
	Context    int      `json:"context"`
	Glob       string   `json:"glob"`
	Include    string   `json:"include"`
	Exclude    string   `json:"exclude"`
	Limit      *int     `json:"limit"`
	Offset     int      `json:"offset"`
}

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a runArgs
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.Pattern == "" && len(a.Patterns) == 0 {
		return core.Feedback("%s: empty pattern", Name)
	}
	if a.Pattern != "" && len(a.Patterns) > 0 {
		return core.Feedback("%s: use pattern or patterns, not both", Name)
	}
	if len(a.Patterns) > 5 {
		return core.Feedback("%s: patterns maximum is 5", Name)
	}
	scope := core.WorkspacePath
	if a.Path != "" {
		abs, err := core.ResolveWorkspacePath(a.Path)
		if err != nil {
			return core.Feedback("%v", err)
		}
		scope = abs
	}
	include := strings.TrimSpace(a.Include)
	if include == "" {
		include = strings.TrimSpace(a.Glob)
	}
	excludes := parseGlobs(a.Exclude)
	ignoreCase := a.IgnoreCase == nil || *a.IgnoreCase

	if runner := core.WorkspaceToolsFrom(ctx); runner != nil {
		payload := map[string]any{
			"root": core.WorkspacePath, "literal": a.Literal,
			"ignore_case": ignoreCase, "context": a.Context, "offset": a.Offset,
		}
		if a.Path != "" {
			payload["path"] = scope
		}
		if a.Pattern != "" {
			payload["pattern"] = a.Pattern
		} else {
			payload["patterns"] = a.Patterns
		}
		if a.Mode != "" {
			payload["mode"] = a.Mode
		}
		if include != "" {
			payload["include"] = include
		}
		if a.Exclude != "" {
			payload["exclude"] = a.Exclude
		}
		if a.Limit != nil {
			payload["limit"] = *a.Limit
		}
		body, _ := json.Marshal(payload)
		res, err := runner.RunTool(ctx, Name, body)
		switch {
		case err == nil && res.OK:
			return core.Result{Content: res.Content}, nil
		case err == nil && !res.OK:
			return core.Feedback("%s: %s", Name, strings.TrimSpace(res.Error))
		case errors.Is(err, unit.ErrToolUnsupported):
		case err != nil:
			return core.Result{}, fmt.Errorf("%s pod tool: %w", Name, err)
		}
	}

	pattern := a.Pattern
	if pattern == "" {
		pattern = a.Patterns[0]
	}

	cmd := []string{"rg", "--no-heading", "--line-number", "--color=never"}
	if ignoreCase {
		cmd = append(cmd, "-i")
	}
	if a.Literal {
		cmd = append(cmd, "-F")
	}
	if include != "" {
		cmd = append(cmd, "--glob", include)
	}
	for _, ex := range excludes {
		cmd = append(cmd, "--glob", "!"+ex)
	}
	cmd = append(cmd, "--", pattern, scope)
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		if !binaryMissingError(err.Error()) {
			return core.Result{}, err
		}
		return fallbackSearch(ctx, env, scope, pattern, include, excludes, ignoreCase, a.Literal)
	}
	if res.ExitCode == 1 && strings.TrimSpace(res.Stderr) == "" {
		return core.Result{Content: ""}, nil
	}
	if binaryMissingError(res.Stderr) {
		return fallbackSearch(ctx, env, scope, pattern, include, excludes, ignoreCase, a.Literal)
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return core.Feedback("%s: exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return core.Result{Content: res.Stdout}, nil
}

func fallbackSearch(ctx context.Context, env unit.Executor, scope, pattern, include string, excludes []string, ignoreCase, literal bool) (core.Result, error) {
	scopeBytes, err := core.EnvTreeBytes(ctx, env, scope)
	if err != nil {
		return core.Feedback("%s: scope size check failed: %v", Name, err)
	}
	if scopeBytes > grepFallbackMaxScopeBytes {
		return core.Feedback("%s: scope exceeds %d byte limit (%d bytes); narrow path or use include/exclude globs", Name, grepFallbackMaxScopeBytes, scopeBytes)
	}

	grepArgs := []string{"grep", "-r", "-n"}
	if ignoreCase {
		grepArgs = append(grepArgs, "-i")
	}
	if literal {
		grepArgs = append(grepArgs, "-F")
	} else {
		grepArgs = append(grepArgs, "-E")
	}
	cmd := append(grepArgs, "--", pattern, scope)
	if include != "" {
		child := append([]string{}, grepArgs[1:]...)
		cmd = append([]string{"find", scope, "-name", include, "-exec", "grep"}, child...)
		cmd = append(cmd, pattern, "{}", "+")
	}
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, err
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return core.Feedback("%s: fallback exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	_ = excludes // grep/find in environment does not apply exclude globs in fallback v1
	return core.Result{Content: strings.TrimRight(res.Stdout, "\n")}, nil
}

func parseGlobs(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func binaryMissingError(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return false
	}
	return strings.Contains(low, "not found") ||
		strings.Contains(low, "no such file") ||
		strings.Contains(low, "is not recognized as an internal or external command") ||
		strings.Contains(low, "executable file not found")
}
