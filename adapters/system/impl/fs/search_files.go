package fs

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

const searchMaxMatches = 200

func searchFiles(p map[string]interface{}) tools.Result {
	pattern := params.PStr(p, "pattern")
	dir := params.PStr(p, "path")
	if dir == "" {
		dir = "."
	}
	include := params.PStr(p, "include")

	// Try ripgrep first
	args := []string{"--line-number", "--no-heading", "--color=never", "-e", pattern}
	if include != "" {
		args = append(args, "--glob", include)
	}
	args = append(args, dir)
	if out, err := exec.Command("rg", args...).CombinedOutput(); err == nil || len(out) > 0 {
		text := strings.TrimSpace(string(out))
		if text == "" {
			return tools.Ok("search_files", "no matches found")
		}
		lines := strings.Split(text, "\n")
		if len(lines) > searchMaxMatches {
			text = strings.Join(lines[:searchMaxMatches], "\n") + "\n... truncated (" + fmt.Sprint(len(lines)) + " total matches)"
		}
		return tools.Ok("search_files", "%s", text)
	}

	// Pure Go fallback
	re, err := regexp.Compile(pattern)
	if err != nil {
		return tools.Fail("search_files", "invalid regex: %v", err)
	}
	var b strings.Builder
	matches := 0
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || matches >= searchMaxMatches {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for i, line := range strings.Split(string(data), "\n") {
			if re.MatchString(line) {
				b.WriteString(fmt.Sprintf("%s:%d:%s\n", path, i+1, line))
				matches++
			}
		}
		return nil
	})
	if b.Len() == 0 {
		return tools.Ok("search_files", "no matches found")
	}
	return tools.Ok("search_files", "%s", strings.TrimSuffix(b.String(), "\n"))
}
