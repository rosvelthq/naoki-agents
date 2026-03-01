package fs

import (
	"os"
	"time"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func fileInfo(p map[string]interface{}) tools.Result {
	path := params.PStr(p, "path")
	info, err := os.Stat(path)
	if err != nil {
		return tools.Fail("file_info", "%v", err)
	}
	return tools.Ok("file_info", "name: %s\nsize: %d bytes\nmode: %s\nmod_time: %s\nis_dir: %v",
		info.Name(), info.Size(), info.Mode(), info.ModTime().Format(time.RFC3339), info.IsDir())
}
