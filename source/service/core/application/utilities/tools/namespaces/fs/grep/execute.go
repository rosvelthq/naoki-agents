package grep

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
	res, err := rt.Exec(ctx, containerID, cmd, core.WorkspacePath)
	if err != nil {
		if !binaryMissingError(err.Error()) {
			return core.Result{}, fmt.Errorf("%s: %w", Name, err)
		}
		return fallbackSearch(ctx, rt, containerID, scope, a.Pattern, include, excludes)
	}
	if res.ExitCode == 1 && strings.TrimSpace(res.Stderr) == "" {
		return core.Result{Content: ""}, nil
	}
	if binaryMissingError(res.Stderr) {
		return fallbackSearch(ctx, rt, containerID, scope, a.Pattern, include, excludes)
	}
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return core.Feedback("%s: exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return core.Result{Content: res.Stdout}, nil
}

const (
	grepFallbackMaxResults   = 1000
	grepFallbackMaxScopeBytes = 32 << 20 // 32 MiB copied from container during fallback
)

func fallbackSearch(ctx context.Context, rt output.ContainerRuntime, containerID, scope, pattern, include string, excludes []string) (core.Result, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return core.Feedback("%s: invalid regex: %v", Name, err)
	}

	scopeBytes, err := core.ContainerTreeBytes(ctx, rt, containerID, scope)
	if err != nil {
		return core.Feedback("%s: scope size check failed: %v", Name, err)
	}
	if scopeBytes > grepFallbackMaxScopeBytes {
		return core.Feedback("%s: scope exceeds %d byte limit (%d bytes); narrow path or use include/exclude globs", Name, grepFallbackMaxScopeBytes, scopeBytes)
	}

	tmpDir, err := os.MkdirTemp("", "tool-grep-*")
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: create temp dir: %w", Name, err)
	}
	defer os.RemoveAll(tmpDir)

	hostRoot := filepath.Join(tmpDir, "scope")
	if err := rt.CopyFrom(ctx, containerID, scope, hostRoot); err != nil {
		return core.Result{}, fmt.Errorf("%s: fallback copy: %w", Name, err)
	}
	info, err := os.Stat(hostRoot)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: fallback stat: %w", Name, err)
	}

	var b strings.Builder
	matches := 0
	appendMatch := func(containerPath string, lineNum int, line string) bool {
		if matches >= grepFallbackMaxResults {
			return false
		}
		fmt.Fprintf(&b, "%s:%d:%s\n", containerPath, lineNum, line)
		matches++
		return true
	}

	searchFile := func(hostPath, containerPath string) error {
		base := path.Base(containerPath)
		rel := strings.TrimPrefix(containerPath, scope)
		rel = strings.TrimPrefix(rel, "/")
		if !allowedByGlobs(base, rel, include, excludes) {
			return nil
		}
		f, err := os.Open(hostPath)
		if err != nil {
			return nil
		}
		defer f.Close()
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		lineNum := 0
		for s.Scan() {
			lineNum++
			if re.MatchString(s.Text()) {
				if !appendMatch(containerPath, lineNum, s.Text()) {
					return filepath.SkipAll
				}
			}
		}
		return nil
	}

	if !info.IsDir() {
		_ = searchFile(hostRoot, scope)
		return core.Result{Content: strings.TrimRight(b.String(), "\n")}, nil
	}

	walkErr := filepath.WalkDir(hostRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(hostRoot, p)
		if err != nil {
			return err
		}
		containerPath := path.Clean(path.Join(scope, filepath.ToSlash(rel)))
		return searchFile(p, containerPath)
	})
	if walkErr != nil && walkErr != filepath.SkipAll {
		return core.Result{}, fmt.Errorf("%s: fallback walk: %w", Name, walkErr)
	}

	return core.Result{Content: strings.TrimRight(b.String(), "\n")}, nil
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

func allowedByGlobs(base, rel, include string, excludes []string) bool {
	if include != "" {
		includeOK := globMatch(include, base, rel)
		if !includeOK {
			return false
		}
	}
	for _, ex := range excludes {
		if globMatch(ex, base, rel) {
			return false
		}
	}
	return true
}

func globMatch(pattern, base, rel string) bool {
	pattern = filepath.ToSlash(pattern)
	if strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, rel)
		return ok
	}
	ok, _ := path.Match(pattern, base)
	return ok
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
