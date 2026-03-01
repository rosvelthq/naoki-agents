package fs

import (
	"os"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func deleteFile(p map[string]interface{}) tools.Result {
	path := params.PStr(p, "path")
	if err := os.Remove(path); err != nil {
		return tools.Fail("delete_file", "%v", err)
	}
	return tools.Ok("delete_file", "deleted %s", path)
}
