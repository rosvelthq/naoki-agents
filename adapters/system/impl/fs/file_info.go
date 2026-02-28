package fs

import (
	"os"
	"time"

	"codara/core/domain"
)

func fileInfo(p map[string]interface{}) domain.ToolResult {
	path := domain.PStr(p, "path")
	info, err := os.Stat(path)
	if err != nil {
		return domain.Fail("file_info", "%v", err)
	}
	return domain.Ok("file_info", "name: %s\nsize: %d bytes\nmode: %s\nmod_time: %s\nis_dir: %v",
		info.Name(), info.Size(), info.Mode(), info.ModTime().Format(time.RFC3339), info.IsDir())
}
