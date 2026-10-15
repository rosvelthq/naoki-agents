package gitdiff

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Ref   string   `json:"ref"`
		Paths []string `json:"paths"`
		Stat  *bool    `json:"stat"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	// Unset stat with no paths: a small diff comes back whole (one call instead
	// of stat-then-hunks); only a large one is summarized.
	if a.Stat == nil && len(a.Paths) == 0 {
		full, err := runDiff(ctx, env, a.Ref, nil, false)
		if err != nil || full.Content != "" && !strings.HasPrefix(full.Content, "files[") && len(full.Content) <= smallDiffBytes {
			return full, err
		}
	}
	stat := len(a.Paths) == 0 && (a.Stat == nil || *a.Stat)
	return runDiff(ctx, env, a.Ref, a.Paths, stat)
}

// smallDiffBytes is the size up to which git_diff returns hunks by default.
const smallDiffBytes = 6 * 1024

func runDiff(ctx context.Context, env unit.Executor, ref string, paths []string, stat bool) (core.Result, error) {
	cmd := []string{"git", "-C", core.WorkspacePath, "diff"}
	if stat {
		cmd = append(cmd, "--numstat")
	}
	a := struct {
		Ref   string
		Paths []string
	}{ref, paths}
	if a.Ref != "" {
		cmd = append(cmd, a.Ref)
	}
	if len(a.Paths) > 0 {
		cmd = append(cmd, "--")
		for _, path := range a.Paths {
			resolved, err := core.ResolveWorkspacePath(path)
			if err != nil {
				return core.Feedback("%v", err)
			}
			cmd = append(cmd, resolved)
		}
	}
	res, err := env.Exec(ctx, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	if res.ExitCode != 0 {
		return core.Feedback("%s: exit %d: %s", Name, res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	if stat {
		return core.Result{Content: formatStat(res.Stdout)}, nil
	}
	return core.Result{Content: formatDiff(res.Stdout)}, nil
}

const maxDiffBytes = 16 * 1024

type diffStat struct {
	path    string
	added   int
	removed int
}

func formatStat(raw string) string {
	stats := make([]diffStat, 0)
	for _, line := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		added, _ := strconv.Atoi(parts[0])
		removed, _ := strconv.Atoi(parts[1])
		stats = append(stats, diffStat{path: parts[2], added: added, removed: removed})
	}
	var added, removed int
	var b strings.Builder
	fmt.Fprintf(&b, "files[%d,]{path,added,removed}:\n", len(stats))
	for _, stat := range stats {
		added += stat.added
		removed += stat.removed
		fmt.Fprintf(&b, "  %s,%d,%d\n", core.TOONString(stat.path), stat.added, stat.removed)
	}
	fmt.Fprintf(&b, "totals{files,added,removed}:\n  %d,%d,%d\n", len(stats), added, removed)
	b.WriteString("hint: call git_diff with paths to see hunks")
	return b.String()
}

func formatDiff(raw string) string {
	if len(raw) <= maxDiffBytes {
		return raw
	}
	cut := cutDiffFiles(raw, maxDiffBytes)
	var header strings.Builder
	header.WriteString("has_more: true\ntruncated: true\n")
	fmt.Fprintf(&header, "cut_files[%d,]{path}:\n", len(cut))
	for _, path := range cut {
		fmt.Fprintf(&header, "  %s\n", core.TOONString(path))
	}
	header.WriteString("diff:\n")
	available := maxDiffBytes - header.Len()
	if available < 0 {
		available = 0
	}
	for available > 0 && !utf8.RuneStart(raw[available]) {
		available--
	}
	return header.String() + raw[:available]
}

func cutDiffFiles(raw string, cutAt int) []string {
	type fileAt struct {
		offset int
		path   string
	}
	var found []fileAt
	for offset := 0; offset < len(raw); {
		next := strings.IndexByte(raw[offset:], '\n')
		end := len(raw)
		if next >= 0 {
			end = offset + next
		}
		line := raw[offset:end]
		if strings.HasPrefix(line, "diff --git a/") {
			fields := strings.Fields(line)
			if len(fields) >= 4 {
				path := strings.TrimPrefix(fields[3], "b/")
				found = append(found, fileAt{offset: offset, path: path})
			}
		}
		if next < 0 {
			break
		}
		offset = end + 1
	}
	if len(found) == 0 {
		return nil
	}
	// The file whose hunks straddle the cut is cut too, so start at the last
	// file header before cutAt.
	start := 0
	for i, file := range found {
		if file.offset >= cutAt {
			break
		}
		start = i
	}
	files := make([]string, 0, len(found)-start)
	for _, file := range found[start:] {
		files = append(files, file.path)
	}
	return files
}
