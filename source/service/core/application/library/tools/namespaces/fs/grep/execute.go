package grep

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

const grepFallbackMaxScopeBytes = 32 << 20 // 32 MiB

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
		Glob    string `json:"glob"`
		Include string `json:"include"`
		Exclude string `json:"exclude"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.Pattern == "" {
		return core.Feedback("%s: empty pattern", Name)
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

	cmd := []string{"rg", "--no-heading", "--line-number", "--color=never"}
	if include != "" {
		cmd = append(cmd, "--glob", include)
	}
	for _, ex := range excludes {
		cmd = append(cmd, "--glob", "!"+ex)
	}
	cmd = append(cmd, "--", a.Pattern, scope)
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		if !binaryMissingError(err.Error()) {
			return core.Result{}, err
		}
		return fallbackSearch(ctx, env, scope, a.Pattern, include, excludes)
	}
	if res.ExitCode == 1 && strings.TrimSpace(res.Stderr) == "" {
		return core.Result{Content: ""}, nil
	}
	if binaryMissingError(res.Stderr) {
		return fallbackSearch(ctx, env, scope, a.Pattern, include, excludes)
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return core.Feedback("%s: exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return core.Result{Content: res.Stdout}, nil
}

func fallbackSearch(ctx context.Context, env unit.Executor, scope, pattern, include string, excludes []string) (core.Result, error) {
	scopeBytes, err := core.EnvTreeBytes(ctx, env, scope)
	if err != nil {
		return core.Feedback("%s: scope size check failed: %v", Name, err)
	}
	if scopeBytes > grepFallbackMaxScopeBytes {
		return core.Feedback("%s: scope exceeds %d byte limit (%d bytes); narrow path or use include/exclude globs", Name, grepFallbackMaxScopeBytes, scopeBytes)
	}

	cmd := []string{"grep", "-r", "-n", "-E", "--", pattern, scope}
	if include != "" {
		cmd = []string{"find", scope, "-name", include, "-exec", "grep", "-n", "-E", pattern, "{}", "+"}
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
