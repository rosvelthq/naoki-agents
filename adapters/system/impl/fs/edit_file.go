package fs

import (
	"os"
	"strings"

	"codara/core/domain"
)

func editFile(p map[string]interface{}) domain.ToolResult {
	path := domain.PStr(p, "path")
	oldStr := domain.PStr(p, "old_string")
	newStr := domain.PStr(p, "new_string")
	replaceAll := domain.PBool(p, "replace_all")

	data, err := os.ReadFile(path)
	if err != nil {
		return domain.Fail("edit_file", "cannot read %s: %v", path, err)
	}
	src := string(data)
	count := strings.Count(src, oldStr)
	if count == 0 {
		return domain.Fail("edit_file", "old_string not found in %s — verify exact whitespace and content", path)
	}
	if count > 1 && !replaceAll {
		return domain.Fail("edit_file", "old_string appears %d times in %s — provide more context or set replace_all:true", count, path)
	}
	var result string
	if replaceAll {
		result = strings.ReplaceAll(src, oldStr, newStr)
	} else {
		result = strings.Replace(src, oldStr, newStr, 1)
	}
	if err := os.WriteFile(path, []byte(result), 0644); err != nil {
		return domain.Fail("edit_file", "write: %v", err)
	}
	return domain.Ok("edit_file", "replaced %d occurrence(s) in %s", count, path)
}
