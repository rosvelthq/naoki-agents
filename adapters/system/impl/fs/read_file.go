package fs

import (
	"os"
	"strings"

	"codara/core/domain"
)

func readFile(p map[string]interface{}) domain.ToolResult {
	path := domain.PStr(p, "path")
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.Fail("read_file", "cannot read %s: %v", path, err)
	}
	startLine := domain.PInt(p, "start_line", 0)
	endLine := domain.PInt(p, "end_line", 0)
	if startLine == 0 && endLine == 0 {
		return domain.Ok("read_file", "%s", string(data))
	}
	lines := strings.Split(string(data), "\n")
	start := startLine - 1
	if start < 0 {
		start = 0
	}
	end := endLine
	if end == 0 || end > len(lines) {
		end = len(lines)
	}
	if start >= end {
		return domain.Fail("read_file", "invalid range %d–%d (file has %d lines)", start+1, end, len(lines))
	}
	var b strings.Builder
	for i := start; i < end; i++ {
		if i > start {
			b.WriteString("\n")
		}
		b.WriteString(strings.TrimSuffix(lines[i], "\r"))
	}
	return domain.Ok("read_file", "%s", b.String())
}
