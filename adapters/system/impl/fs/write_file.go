package fs

import (
	"os"
	"path/filepath"

	"codara/core/domain"
)

func writeFile(p map[string]interface{}) domain.ToolResult {
	path := domain.PStr(p, "path")
	content := domain.PStr(p, "content")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return domain.Fail("write_file", "mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return domain.Fail("write_file", "cannot write %s: %v", path, err)
	}
	return domain.Ok("write_file", "wrote %s (%d bytes)", path, len(content))
}
