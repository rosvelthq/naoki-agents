package fs

import (
	"os"
	"path/filepath"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func writeFile(p map[string]interface{}) tools.Result {
	path := params.PStr(p, "path")
	content := params.PStr(p, "content")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return tools.Fail("write_file", "mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return tools.Fail("write_file", "cannot write %s: %v", path, err)
	}
	return tools.Ok("write_file", "wrote %s (%d bytes)", path, len(content))
}
