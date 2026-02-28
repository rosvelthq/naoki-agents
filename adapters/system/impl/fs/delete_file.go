package fs

import (
	"os"

	"codara/core/domain"
)

func deleteFile(p map[string]interface{}) domain.ToolResult {
	path := domain.PStr(p, "path")
	if err := os.Remove(path); err != nil {
		return domain.Fail("delete_file", "%v", err)
	}
	return domain.Ok("delete_file", "deleted %s", path)
}
